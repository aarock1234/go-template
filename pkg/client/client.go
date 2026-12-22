// Package client provides browser-fingerprinted HTTP requests, custom
// cookie storage, and proxy support.
package client

import (
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	http "github.com/aarock1234/fphttp/v2"
)

// Client sends requests as a selected browser release and owns its cookie
// storage. It is safe for concurrent use. Use New to initialize it.
type Client struct {
	http    *http.Client
	jar     *CookieJar
	profile *http.Profile

	browser              http.Browser
	platform             http.Platform
	version              http.Version
	proxy                atomic.Pointer[Proxy]
	timeout              time.Duration
	checkRedirect        func(req *http.Request, via []*http.Request) error
	headerOverrides      http.Header
	disableDecompression bool
	insecureSkipVerify   bool
}

// Do sends req with the browser's headers, cookies, and redirect handling.
// Set req.Destination and req.Initiator to make it look like a fetch, a
// script, or an image rather than a page load. The caller owns the returned
// response body and must close it.
func (c *Client) Do(req *http.Request) (*http.Response, error) {
	return c.http.Do(req)
}

// Profile returns a copy of the profile the client sends requests with.
func (c *Client) Profile() *http.Profile {
	return c.profile.Clone()
}

// SetCookies stores cookies in the jar as if u had set them.
func (c *Client) SetCookies(u *url.URL, cookies []*http.Cookie) {
	c.jar.SetCookies(u, cookies)
}

// SetCookieString parses cookieString and stores the cookies for domain and
// its subdomains, skipping names in exclude. A leading www. is removed.
func (c *Client) SetCookieString(domain, cookieString string, exclude ...string) error {
	cookies, err := ParseCookies(cookieString)
	if err != nil {
		return err
	}

	domain = strings.TrimPrefix(strings.TrimPrefix(domain, "."), "www.")
	kept := make([]*http.Cookie, 0, len(cookies))
	for _, cookie := range cookies {
		if slices.Contains(exclude, cookie.Name) {
			continue
		}

		cookie.Domain = domain
		kept = append(kept, cookie)
	}

	c.jar.SetCookies(&url.URL{
		Scheme: "https",
		Host:   domain,
	}, kept)

	return nil
}

// FindCookie returns the named cookie that would be sent to domain.
func (c *Client) FindCookie(name, domain string) (*http.Cookie, bool) {
	for _, cookie := range c.Cookies(domain) {
		if cookie.Name == name {
			return cookie, true
		}
	}

	return nil, false
}

// Cookies returns copies of the cookies that would be sent to domain.
// A leading-dot domain is looked up as its www host.
func (c *Client) Cookies(domain string) []*http.Cookie {
	if strings.HasPrefix(domain, ".") {
		domain = "www" + domain
	}

	return c.jar.Cookies(&url.URL{
		Scheme: "https",
		Host:   domain,
	})
}

// CookieString returns the cookies that would be sent to domain in header form.
func (c *Client) CookieString(domain string) string {
	return cookieHeader(c.Cookies(domain))
}

// SnapshotCookies returns a JSON-serializable copy of all unexpired cookies
// currently held by the client.
func (c *Client) SnapshotCookies() JarSnapshot {
	return c.jar.Snapshot()
}

// RestoreCookies replaces the client's stored cookies with the unexpired
// cookies from snapshot.
func (c *Client) RestoreCookies(snapshot JarSnapshot) {
	c.jar.Restore(snapshot)
}

// ClearCookies removes all cookies.
func (c *Client) ClearCookies() {
	c.jar.Clear()
}

// UserAgent returns the User-Agent header the client sends.
func (c *Client) UserAgent() string {
	return c.profile.Header.Get("User-Agent")
}

// Proxy returns a copy of the active proxy configuration, or nil when using
// the process environment proxy settings.
func (c *Client) Proxy() *Proxy {
	p := c.proxy.Load()
	if p == nil {
		return nil
	}

	copied := *p

	return &copied
}

// SetProxy switches the proxy used for subsequent requests to a copy of p.
// Passing nil clears the configured proxy so requests follow the
// HTTP_PROXY, HTTPS_PROXY, and NO_PROXY environment variables.
func (c *Client) SetProxy(p *Proxy) {
	if p == nil {
		c.proxy.Store(nil)

		return
	}

	copied := *p
	c.proxy.Store(&copied)
}

// Close closes idle connections. It is safe to call multiple times.
func (c *Client) Close() {
	c.http.CloseIdleConnections()
}
