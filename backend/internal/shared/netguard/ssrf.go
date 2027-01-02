package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"syscall"
	"time"
)

var (
	ErrBlockedAddress = errors.New("outbound address blocked by SSRF guard")
	ErrInvalidURL     = errors.New("invalid external HTTP(S) URL")

	prefixThisNet = netip.MustParsePrefix("0.0.0.0/8")
	prefixCGNAT   = netip.MustParsePrefix("100.64.0.0/10")
	prefixBench   = netip.MustParsePrefix("198.18.0.0/15")
)

// AllowPrivateFromEnv returns true only when ALLOW_PRIVATE_UPSTREAM_URLS is explicitly "true".
func AllowPrivateFromEnv() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("ALLOW_PRIVATE_UPSTREAM_URLS")), "true")
}

func isProdEnv() bool {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	return env == "prod" || env == "production"
}

// SameSchemeAndHost checks whether two HTTP(S) URLs share the exact same scheme and host (including port).
func SameSchemeAndHost(rawA, rawB string) bool {
	ua, errA := url.Parse(strings.TrimSpace(rawA))
	ub, errB := url.Parse(strings.TrimSpace(rawB))
	if errA != nil || errB != nil || ua.Hostname() == "" || ub.Hostname() == "" {
		return false
	}
	if !strings.EqualFold(ua.Scheme, ub.Scheme) {
		return false
	}
	return strings.EqualFold(canonicalHostPort(ua), canonicalHostPort(ub))
}

func canonicalHostPort(u *url.URL) string {
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if port == "" {
		switch strings.ToLower(u.Scheme) {
		case "https":
			port = "443"
		case "http":
			port = "80"
		}
	}
	return net.JoinHostPort(host, port)
}

// CheckAddr validates a resolved netip.Addr against SSRF blocklists.
func CheckAddr(addr netip.Addr, allowPrivate bool) error {
	if !addr.IsValid() {
		return ErrBlockedAddress
	}
	addr = addr.Unmap()
	if addr.IsUnspecified() || addr.IsMulticast() || addr.IsLinkLocalMulticast() {
		return fmt.Errorf("%w: %s", ErrBlockedAddress, addr.String())
	}
	if addr.Is4() && prefixThisNet.Contains(addr) {
		return fmt.Errorf("%w: %s", ErrBlockedAddress, addr.String())
	}
	if allowPrivate {
		return nil
	}
	if addr.IsLoopback() {
		if !isProdEnv() {
			return nil
		}
		return fmt.Errorf("%w: loopback %s", ErrBlockedAddress, addr.String())
	}
	if addr.IsPrivate() || addr.IsLinkLocalUnicast() {
		return fmt.Errorf("%w: private/link-local %s", ErrBlockedAddress, addr.String())
	}
	if addr.Is4() && (prefixCGNAT.Contains(addr) || prefixBench.Contains(addr)) {
		return fmt.Errorf("%w: reserved/cgnat %s", ErrBlockedAddress, addr.String())
	}
	return nil
}

// ValidateExternalURL validates URL scheme, syntax, and currently resolved IP addresses.
func ValidateExternalURL(rawURL string, allowPrivate bool) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return ErrInvalidURL
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return ErrInvalidURL
	}
	host := u.Hostname()
	if ip, err := netip.ParseAddr(host); err == nil {
		return CheckAddr(ip, allowPrivate)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(addrs) == 0 {
		return fmt.Errorf("%w: DNS lookup failed for %s", ErrBlockedAddress, host)
	}
	for _, addr := range addrs {
		if err := CheckAddr(addr, allowPrivate); err != nil {
			return err
		}
	}
	return nil
}

func newSafeDialContext(timeout time.Duration, allowPrivate bool) func(ctx context.Context, network, addr string) (net.Conn, error) {
	dialTimeout := timeout
	if dialTimeout <= 0 || dialTimeout > 15*time.Second {
		dialTimeout = 10 * time.Second
	}
	dialer := &net.Dialer{
		Timeout:   dialTimeout,
		KeepAlive: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil {
				return fmt.Errorf("%w: invalid dial target %s", ErrBlockedAddress, address)
			}
			return CheckAddr(ap.Addr(), allowPrivate)
		},
	}

	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidURL, err)
		}
		if ip, pErr := netip.ParseAddr(host); pErr == nil {
			if err := CheckAddr(ip, allowPrivate); err != nil {
				return nil, err
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
		}

		resolveCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		addrs, err := net.DefaultResolver.LookupNetIP(resolveCtx, "ip", host)
		cancel()
		if err != nil || len(addrs) == 0 {
			return nil, fmt.Errorf("%w: DNS lookup failed for %s", ErrBlockedAddress, host)
		}
		for _, ip := range addrs {
			if err := CheckAddr(ip, allowPrivate); err != nil {
				return nil, err
			}
		}
		var lastErr error
		for _, ip := range addrs {
			conn, dErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
			if dErr == nil {
				return conn, nil
			}
			lastErr = dErr
		}
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, ErrBlockedAddress
	}
}

// NewSafeHTTPClient constructs an *http.Client whose DialContext/Control blocks private/IMDS/loopback IPs at connect time
// and whose CheckRedirect re-validates redirect targets and strips sensitive auth headers across hosts.
func NewSafeHTTPClient(timeout time.Duration, allowPrivate bool, extraStripHeaders ...string) *http.Client {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           newSafeDialContext(timeout, allowPrivate),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("stopped after 5 redirects")
			}
			if err := ValidateExternalURL(req.URL.String(), allowPrivate); err != nil {
				return err
			}
			if len(via) > 0 && !SameSchemeAndHost(via[0].URL.String(), req.URL.String()) {
				req.Header.Del("Authorization")
				req.Header.Del("X-Api-Key")
				req.Header.Del("X-Goog-Api-Key")
				req.Header.Del("Cookie")
				for _, h := range extraStripHeaders {
					if clean := strings.TrimSpace(h); clean != "" {
						req.Header.Del(clean)
					}
				}
			}
			return nil
		},
	}
}

// NewSafeNoRedirectHTTPClient constructs a safe *http.Client that never follows HTTP 3xx redirects.
func NewSafeNoRedirectHTTPClient(timeout time.Duration, allowPrivate bool) *http.Client {
	cli := NewSafeHTTPClient(timeout, allowPrivate)
	cli.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return cli
}
