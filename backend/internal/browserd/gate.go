package browserd

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync"
	"time"
)

// gate is the only way out of the browser: an HTTP proxy on loopback that
// Chrome is started with, which connects to the allowed origins and
// refuses everything else. Whatever a page does to reach another host
// (fetch, an image, a redirect, a WebSocket, a worker) goes through it,
// since it sits below the page, at the network. Intercepting requests
// from inside the browser missed WebSockets.
type gate struct {
	// hosts are the allowed "host:port"s.
	hosts map[string]bool
	ln    net.Listener
	srv   *http.Server
	fwd   *httputil.ReverseProxy

	mu     sync.Mutex
	logged map[string]time.Time
}

// hostPort is the host:port an origin's requests connect to.
func hostPort(u *url.URL) string {
	if u.Port() != "" {
		return u.Host
	}
	if u.Scheme == "https" || u.Scheme == "wss" {
		return net.JoinHostPort(u.Hostname(), "443")
	}
	return net.JoinHostPort(u.Hostname(), "80")
}

// newGate starts a gate for the allowed origins ("scheme://host[:port]").
func newGate(origins map[string]bool) (*gate, error) {
	g := &gate{hosts: map[string]bool{}}
	for o := range origins {
		u, err := url.Parse(o)
		if err != nil {
			return nil, err
		}
		g.hosts[hostPort(u)] = true
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	g.ln = ln
	g.fwd = &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) { r.Out.URL = r.In.URL },
		Transport: &http.Transport{
			Proxy:                 nil,
			DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
			ResponseHeaderTimeout: 60 * time.Second,
		},
	}
	g.srv = &http.Server{Handler: g, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = g.srv.Serve(ln) }()
	return g, nil
}

// addr is what Chrome's --proxy-server is set to.
func (g *gate) addr() string { return "http://" + g.ln.Addr().String() }

func (g *gate) close() { _ = g.srv.Close() }

func (g *gate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		// https and WebSockets: a tunnel to host:port.
		if !g.hosts[r.Host] {
			g.refuse(w, r.Host)
			return
		}
		g.tunnel(w, r)
		return
	}
	// Plain http: the request line carries the whole URL.
	if !r.URL.IsAbs() || r.URL.Scheme != "http" || !g.hosts[hostPort(r.URL)] {
		g.refuse(w, r.URL.Host)
		return
	}
	g.fwd.ServeHTTP(w, r)
}

func (g *gate) refuse(w http.ResponseWriter, host string) {
	// Chrome itself calls home (updates, sign-in checks) and keeps trying,
	// so each host is logged once a minute at most.
	g.mu.Lock()
	quiet := time.Since(g.logged[host]) < time.Minute
	if !quiet {
		if g.logged == nil || len(g.logged) > 1000 {
			g.logged = map[string]time.Time{}
		}
		g.logged[host] = time.Now()
	}
	g.mu.Unlock()
	if !quiet {
		slog.Warn("blocked a connection off the allowed origins", "host", host)
	}
	http.Error(w, "browserd: not an allowed origin", http.StatusForbidden)
}

func (g *gate) tunnel(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	up, err := (&net.Dialer{}).DialContext(ctx, "tcp", r.Host)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer up.Close()
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "can't tunnel", http.StatusInternalServerError)
		return
	}
	down, buf, err := hj.Hijack()
	if err != nil {
		return
	}
	defer down.Close()
	if _, err := down.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
		return
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		_, _ = io.Copy(up, buf) // what Chrome sent ahead, then the rest
		if c, ok := up.(*net.TCPConn); ok {
			_ = c.CloseWrite()
		}
	})
	wg.Go(func() {
		_, _ = io.Copy(down, up)
		if c, ok := down.(*net.TCPConn); ok {
			_ = c.CloseWrite()
		}
	})
	wg.Wait()
}
