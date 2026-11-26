package mcpserver

import (
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"anuragpradhan.dev/backend/internal/oauth"
	"anuragpradhan.dev/backend/internal/publishing"
	"anuragpradhan.dev/backend/internal/store"
)

// Upload links let the user get an image from their own device into a post
// while talking to Claude, which can't reach their files. request_image_upload
// makes one; the link itself is the only credential, works once, and runs
// out after UploadTTL. A browser gets a small form; a terminal can post to
// the same URL with curl and gets JSON back.

var uploadTmpl = template.Must(template.New("upload").Parse(`<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>Upload an image</title>
<style>
  :root { color-scheme: light dark; --fg: #1a1a1a; --bg: #fafaf7; --muted: #666; --line: #ddd; }
  @media (prefers-color-scheme: dark) { :root { --fg: #eee; --bg: #161616; --muted: #aaa; --line: #333; } }
  body { margin: 0; padding: 48px 16px; background: var(--bg); color: var(--fg); font: 16px/1.5 system-ui, sans-serif; }
  main { max-width: 520px; margin: 0 auto; }
  h1 { font-size: 1.4rem; margin: 0 0 8px; }
  p { color: var(--muted); }
  input[type=file] { display: block; width: 100%; margin: 24px 0; padding: 16px; border: 1px dashed var(--line); border-radius: 8px; box-sizing: border-box; }
  button { font: inherit; padding: 10px 20px; border-radius: 8px; border: 0; background: var(--fg); color: var(--bg); cursor: pointer; }
  code { word-break: break-all; }
</style>
<main>
{{if .Done}}
  <h1>Uploaded</h1>
  <p>Tell Claude it's done. The image is saved as <code>{{.Ref}}</code>.</p>
{{else if .Gone}}
  <h1>This link has run out</h1>
  <p>Upload links work once, for ten minutes. Ask Claude for a new one.</p>
{{else}}
  <h1>Upload an image</h1>
  <p>For the post <code>{{.Slug}}</code>. PNG, JPEG, GIF, WebP or SVG, up to 10 MB.</p>
  {{if .Error}}<p role="alert"><strong>{{.Error}}</strong></p>{{end}}
  <form method="post" enctype="multipart/form-data">
    <input type="file" name="file" accept="image/png,image/jpeg,image/gif,image/webp,image/svg+xml" required>
    <button type="submit">Upload</button>
  </form>
{{end}}
</main>
</html>
`))

type uploadView struct {
	Slug, Ref, Error string
	Done, Gone       bool
}

func wantsHTML(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, v uploadView) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer") // the URL is the secret
	h.Set("X-Content-Type-Options", "nosniff")
	if !wantsHTML(r) {
		h.Set("Content-Type", "application/json")
		w.WriteHeader(status)
		body := map[string]string{}
		switch {
		case v.Done:
			img := imageResult(v.Ref)
			body["ref"], body["markdown"] = img.Ref, img.Markdown
		case v.Gone:
			body["error"] = "this upload link has expired or was used"
		case v.Error != "":
			body["error"] = v.Error
		}
		_ = json.NewEncoder(w).Encode(body)
		return
	}
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'")
	w.WriteHeader(status)
	if err := uploadTmpl.Execute(w, v); err != nil {
		slog.Error("upload page", "err", err)
	}
}

// link returns the upload link's row, or renders why it can't be used.
func (s *Server) link(w http.ResponseWriter, r *http.Request) ([]byte, store.Secret, bool) {
	hash := oauth.Hash(r.PathValue("token"))
	sec, err := s.store.GetSecret(r.Context(), hash, store.SecretUpload)
	switch {
	case errors.Is(err, store.ErrNotFound) || (err == nil && sec.UsedAt != nil):
		s.render(w, r, http.StatusGone, uploadView{Gone: true})
		return nil, store.Secret{}, false
	case err != nil:
		slog.Error("upload: read link", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return nil, store.Secret{}, false
	}
	return hash, sec, true
}

func (s *Server) uploadPage(w http.ResponseWriter, r *http.Request) {
	if _, sec, ok := s.link(w, r); ok {
		s.render(w, r, http.StatusOK, uploadView{Slug: sec.Slug})
	}
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	hash, sec, ok := s.link(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, publishing.MaxImageBytes+1<<20)
	f, fh, err := r.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		msg := "Choose an image to upload."
		if errors.As(err, &tooBig) {
			msg = "Images must be under 10 MB."
		}
		s.render(w, r, http.StatusBadRequest, uploadView{Slug: sec.Slug, Error: msg})
		return
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		s.render(w, r, http.StatusBadRequest, uploadView{Slug: sec.Slug, Error: "The upload didn't finish. Try again."})
		return
	}

	ref, err := s.pub.UploadImage(r.Context(), sec.Slug, fh.Filename, data)
	var invalid *publishing.InvalidError
	switch {
	case errors.As(err, &invalid):
		s.render(w, r, http.StatusUnprocessableEntity, uploadView{Slug: sec.Slug, Error: invalid.Error()})
		return
	case err != nil:
		slog.Error("upload: store image", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if err := s.store.FinishUpload(r.Context(), hash, ref); err != nil {
		// Used or run out while this upload was in flight. The image is
		// stored all the same; it just isn't reported to get_image_upload.
		slog.Warn("upload: finish", "err", err)
		s.render(w, r, http.StatusGone, uploadView{Gone: true})
		return
	}
	s.render(w, r, http.StatusOK, uploadView{Done: true, Ref: ref})
}
