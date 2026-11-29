package browserd

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"anuragpradhan.dev/backend/internal/pdf"
)

// Every way a page might reach another origin is refused at the gate: the
// other server must see nothing at all. (Intercepting requests inside the
// browser let the WebSocket through.)
func TestNothingLeavesTheAllowedOrigins(t *testing.T) {
	chrome, ok := pdf.FindChrome()
	if !ok {
		t.Skip("no Chrome")
	}
	var mu sync.Mutex
	reached := map[string]int{}
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		reached[r.URL.Path]++
		mu.Unlock()
		w.Header().Set("Access-Control-Allow-Origin", "*")
		io.WriteString(w, "x")
	}))
	defer other.Close()
	var pages *httptest.Server
	pages = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/worker.js":
			w.Header().Set("Content-Type", "text/javascript")
			io.WriteString(w, `fetch("`+other.URL+`/from-worker").then(() => postMessage("reached"), () => postMessage("blocked"))`)
		case "/redirect":
			http.Redirect(w, r, other.URL+"/from-redirect", http.StatusFound)
		default:
			io.WriteString(w, `<!doctype html><body><script>
			const out = {};
			const finish = () => { if (Object.keys(out).length < 5) return; const d = document.createElement("div"); d.id = "done"; d.textContent = JSON.stringify(out); document.body.append(d); };
			const ws = new WebSocket("`+strings.Replace(other.URL, "http", "ws", 1)+`/from-websocket");
			ws.onopen = () => { out.ws = "reached"; finish(); }; ws.onerror = () => { out.ws = "blocked"; finish(); };
			const w = new Worker("/worker.js"); w.onmessage = (e) => { out.worker = e.data; finish(); };
			const img = new Image(); img.onload = () => { out.img = "reached"; finish(); }; img.onerror = () => { out.img = "blocked"; finish(); }; img.src = "`+other.URL+`/from-img";
			fetch("/redirect").then(() => { out.redirect = "reached"; finish(); }, () => { out.redirect = "blocked"; finish(); });
			out.beacon = navigator.sendBeacon("`+other.URL+`/from-beacon", "x") ? "sent" : "refused"; finish();
			</script>`)
		}
	}))
	defer pages.Close()
	s, err := New(Config{Token: token, Allowed: []string{pages.URL}, ChromePath: chrome.Path})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	api := httptest.NewServer(s.Handler())
	defer api.Close()
	res, body := post(t, api.URL, "/content", token, map[string]string{"url": pages.URL + "/", "wait_for": "#done"})
	var out struct{ HTML string }
	json.Unmarshal(body, &out)
	i := strings.Index(out.HTML, `id="done">`)
	if res.StatusCode != http.StatusOK || i < 0 {
		t.Fatalf("%d %s", res.StatusCode, body)
	}
	said := out.HTML[i:]
	for _, want := range []string{`"ws":"blocked"`, `"img":"blocked"`, `"redirect":"blocked"`, `"worker":"blocked"`} {
		if !strings.Contains(said, want) {
			t.Errorf("page says %.200s, want %s", said, want)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(reached) != 0 {
		t.Errorf("the other server was reached: %v", reached)
	}
}
