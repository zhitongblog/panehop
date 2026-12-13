package netutil

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

var fallbackDNSServers = []string{
	"223.5.5.5:53",
	"1.1.1.1:53",
	"8.8.8.8:53",
}

// IsLocalOrIPHost reports whether host is a literal IP, localhost, .local, or single-label hostname.
func IsLocalOrIPHost(host string) bool {
	if net.ParseIP(host) != nil {
		return true
	}
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	return h == "localhost" || strings.HasSuffix(h, ".local") || !strings.Contains(h, ".")
}

// IsDNSError reports whether err looks like a DNS resolution failure.
func IsDNSError(err error) bool {
	if err == nil {
		return false
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return true
	}
	return strings.Contains(err.Error(), "lookup ")
}

func resolveWithFallbackDNS(ctx context.Context, host string) ([]string, error) {
	var lastErr error
	for _, dnsAddr := range fallbackDNSServers {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		r := &net.Resolver{
			PreferGo: true,
			Dial: func(dctx context.Context, _, _ string) (net.Conn, error) {
				d := net.Dialer{Timeout: 2500 * time.Millisecond}
				return d.DialContext(dctx, "udp", dnsAddr)
			},
		}
		lookupCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
		addrs, err := r.LookupHost(lookupCtx, host)
		cancel()
		if err == nil && len(addrs) > 0 {
			return addrs, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("fallback DNS returned no addresses for %s", host)
	}
	return nil, lastErr
}

// DialWithDNSFallback tries the system resolver first (with a short 4s timeout) and falls back
// to public DNS resolvers when the local/VPN DNS stalls or fails on a public domain.
func DialWithDNSFallback(ctx context.Context, network, addr string) (net.Conn, error) {
	baseDialer := &net.Dialer{
		Timeout:   4 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	conn, err := baseDialer.DialContext(ctx, network, addr)
	if err == nil || ctx.Err() != nil || !IsDNSError(err) {
		return conn, err
	}

	host, port, splitErr := net.SplitHostPort(addr)
	if splitErr != nil || IsLocalOrIPHost(host) {
		return nil, err
	}

	ips, dnsErr := resolveWithFallbackDNS(ctx, host)
	if dnsErr != nil {
		return nil, err
	}

	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	var lastDialErr error
	for _, ip := range ips {
		c, derr := dialer.DialContext(ctx, network, net.JoinHostPort(ip, port))
		if derr == nil {
			return c, nil
		}
		lastDialErr = derr
	}
	if lastDialErr != nil {
		return nil, lastDialErr
	}
	return nil, err
}

type proxyFallbackTransport struct {
	proxied *http.Transport
	direct  *http.Transport
}

func (t *proxyFallbackTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.proxied.RoundTrip(req)
	if err == nil || req.Context().Err() != nil {
		return resp, err
	}
	p, pErr := http.ProxyFromEnvironment(req)
	if pErr != nil || p == nil {
		return nil, err
	}
	if req.Body != nil && req.GetBody == nil {
		return nil, err
	}
	retryReq := req.Clone(req.Context())
	if req.GetBody != nil {
		body, bErr := req.GetBody()
		if bErr != nil {
			return nil, err
		}
		retryReq.Body = body
	}
	directResp, directErr := t.direct.RoundTrip(retryReq)
	if directErr == nil {
		return directResp, nil
	}
	return nil, err
}

// NewHTTPClient returns an http.Client configured with proxy support (auto-falling back to direct
// if a local proxy port is closed) and DNS-fallback dialing.
func NewHTTPClient(timeout time.Duration) *http.Client {
	proxied := http.DefaultTransport.(*http.Transport).Clone()
	proxied.Proxy = http.ProxyFromEnvironment
	proxied.DialContext = DialWithDNSFallback

	direct := http.DefaultTransport.(*http.Transport).Clone()
	direct.Proxy = nil
	direct.DialContext = DialWithDNSFallback

	return &http.Client{
		Timeout: timeout,
		Transport: &proxyFallbackTransport{
			proxied: proxied,
			direct:  direct,
		},
	}
}
