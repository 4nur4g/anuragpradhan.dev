package resume

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"time"

	"anuragpradhan.dev/backend/internal/pdf"
	"anuragpradhan.dev/backend/internal/purge"
	"anuragpradhan.dev/backend/internal/store"
)

// Each published version is printed to PDF: the printer (Cloudflare, or a
// local Chrome) loads SITE_URL/resume?print=<token>, the site renders that
// exact version for print, and the PDF goes to the bucket under a
// content-hashed key, recorded on the version's row. /resume.pdf serves
// the newest one (store.LatestResumePDF).
//
// The token is the version and an HMAC of it under the admin token, which
// the site holds too (frontend/src/lib/print.ts), so only the printer can
// ask the site for a version other than the newest.

// Printing is how the service prints versions. Nil turns printing off.
type Printing struct {
	Printer pdf.Printer
	Bucket  Bucket
	// SiteURL is the site's public address, which the printer loads.
	SiteURL string
	// Secret signs print tokens: the admin token.
	Secret string
	// Go runs a print in the background; nil means `go f()`. Tests run it
	// in place.
	Go func(f func())
}

// Bucket is where PDFs go; *storage.Client is one.
type Bucket interface {
	Put(ctx context.Context, key, contentType string, body []byte) error
}

// printTimeout bounds one print, Cloudflare's page load included.
const printTimeout = 2 * time.Minute

// PrintToken is what the site checks before rendering version for print.
// Kept in step with frontend/src/lib/print.ts; TestPrintTokenMatchesSite
// pins both to the same value.
func PrintToken(secret string, version int) string {
	v := strconv.Itoa(version)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("resume-print:" + v))
	return v + "." + hex.EncodeToString(mac.Sum(nil))[:32]
}

// PrintURL is the page the printer loads for version.
func (p *Printing) PrintURL(version int) string {
	return p.SiteURL + "/resume?print=" + url.QueryEscape(PrintToken(p.Secret, version))
}

// PrintVersion marks version as printing and prints it in the background.
// store.ErrNotFound if there's no such version; an error if printing is off.
func (s *Service) PrintVersion(ctx context.Context, version int) error {
	if s.Printing == nil {
		return errors.New("printing is off: the API has no printer configured")
	}
	if err := s.Store.MarkResumePDFPending(ctx, version); err != nil {
		return err
	}
	run := s.Printing.Go
	if run == nil {
		run = func(f func()) { go f() }
	}
	run(func() { s.print(version) })
	return nil
}

// print prints version and records the outcome. Readers keep the previous
// PDF until it succeeds.
func (s *Service) print(version int) {
	ctx, cancel := context.WithTimeout(context.Background(), printTimeout)
	defer cancel()
	p := s.Printing
	fail := func(err error) {
		slog.Error("resume pdf", "version", version, "err", err)
		if err := s.Store.SetResumePDF(ctx, version, store.ResumePDF{Status: "failed", Error: err.Error()}); err != nil {
			slog.Error("resume pdf: record failure", "version", version, "err", err)
		}
	}

	b, err := p.Printer.Print(ctx, p.PrintURL(version))
	if err != nil {
		fail(err)
		return
	}
	sum := sha256.Sum256(b)
	key := fmt.Sprintf("resume/resume.%s.pdf", hex.EncodeToString(sum[:8]))
	if err := p.Bucket.Put(ctx, key, "application/pdf", b); err != nil {
		fail(fmt.Errorf("store PDF: %w", err))
		return
	}
	pages := pdf.Pages(b)
	if err := s.Store.SetResumePDF(ctx, version, store.ResumePDF{Status: "ready", Key: key, Pages: pages}); err != nil {
		slog.Error("resume pdf: record", "version", version, "err", err)
		return
	}
	slog.Info("resume pdf printed", "version", version, "key", key, "pages", pages, "bytes", len(b))
	// /resume.pdf is cached at the edge with the pages; the publish purged
	// them before this PDF existed.
	if s.Purge != nil {
		if err := s.Purge.Tags(ctx, purge.HTML); err != nil {
			slog.Error("purge after resume pdf", "version", version, "err", err)
		}
	}
}

// PrintMissing prints the newest version if it has no PDF from a finished
// print: version 1 after migration 0006, a version published while printing
// was off, one whose print failed, or one left "pending" by a restart
// mid-print. Run once at startup.
func (s *Service) PrintMissing(ctx context.Context) {
	if s.Printing == nil {
		return
	}
	v, err := s.Store.LatestResume(ctx)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			slog.Error("resume pdf: find latest", "err", err)
		}
		return
	}
	if v.PDF.Status == "ready" {
		return
	}
	slog.Info("resume pdf: printing a version that has none", "version", v.Version, "was", v.PDF.Status)
	if err := s.PrintVersion(ctx, v.Version); err != nil {
		slog.Error("resume pdf", "version", v.Version, "err", err)
	}
}
