// Package safefetch fetches URLs that someone else chose: an image Claude
// was asked to add to a post, or an OAuth client's metadata document. Such
// a URL must not be able to reach this service's own network (the database,
// Railway's private network, cloud metadata endpoints), so the client only
// connects to public internet addresses, over https, and reads a bounded
// amount.
package safefetch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"
)

// ErrNotPublic is returned for a URL that resolves to a private address.
var ErrNotPublic = errors.New("address is not on the public internet")

// ErrTooBig is returned when a response is over the limit.
var ErrTooBig = errors.New("response is too big")

// Client fetches public https URLs.
type Client struct {
	HTTP *http.Client
}

// New returns a client that refuses private addresses, checked when each
// connection is made, so a DNS answer can't swap in a private address after
// a check.
func New() *Client {
	dialer := &net.Dialer{
		Timeout: 5 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip, err := netip.ParseAddr(host)
			if err != nil || !Public(ip) {
				return ErrNotPublic
			}
			return nil
		},
	}
	return &Client{HTTP: &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			Proxy:                 nil, // never through a proxy that could reach inside
			DialContext:           dialer.DialContext,
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: 10 * time.Second,
			MaxIdleConns:          4,
			IdleConnTimeout:       30 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "https" {
				return errors.New("redirected away from https")
			}
			return nil
		},
	}}
}

// Response is a fetched body and its declared type.
type Response struct {
	Body        []byte
	ContentType string
	URL         *url.URL // after redirects
}

// Get fetches an https URL, reading at most limit bytes.
func (c *Client) Get(ctx context.Context, rawURL string, limit int64) (Response, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return Response{}, fmt.Errorf("%q is not an https URL", rawURL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Response{}, err
	}
	req.Header.Set("User-Agent", "anuragpradhan.dev-blog/1")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return Response{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Response{}, fmt.Errorf("%s answered %s", u.Host, res.Status)
	}
	if res.ContentLength > limit {
		return Response{}, ErrTooBig
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return Response{}, err
	}
	if int64(len(body)) > limit {
		return Response{}, ErrTooBig
	}
	return Response{Body: body, ContentType: res.Header.Get("Content-Type"), URL: res.Request.URL}, nil
}

// reserved are ranges that aren't on the public internet beyond what
// netip.Addr's own predicates cover.
var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), // benchmarking
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), // NAT64 can map to private IPv4
	netip.MustParsePrefix("2001:db8::/32"),
}

// Public reports whether ip is a public unicast address.
func Public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() ||
		ip.IsMulticast() || !ip.IsGlobalUnicast() {
		return false
	}
	for _, p := range reserved {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}
