// Package netguard prevents server-side request forgery (SSRF).
//
// TestBud sends HTTP requests to user-supplied URLs. Without a guard, a user
// could point a run at cloud metadata (169.254.169.254), localhost, or private
// networks reachable from the server. The guard is enforced in the dialer's
// Control hook, i.e. on the IP actually being connected to after DNS
// resolution, which also defeats DNS-rebinding tricks.
package netguard

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// ErrBlockedAddress is returned when a connection to a non-public address is attempted.
var ErrBlockedAddress = errors.New("destination address is not allowed")

// Policy controls which destinations outbound requests may reach.
type Policy struct {
	// AllowPrivate permits loopback/private/link-local destinations. Only for
	// local development (e.g. testing a mock server on localhost).
	AllowPrivate bool
}

// Additional non-public ranges not covered by netip.Addr helper methods.
var blockedPrefixes = mustPrefixes(
	"0.0.0.0/8",          // "this" network
	"100.64.0.0/10",      // carrier-grade NAT
	"192.0.0.0/24",       // IETF protocol assignments
	"192.0.2.0/24",       // TEST-NET-1
	"198.18.0.0/15",      // benchmarking
	"198.51.100.0/24",    // TEST-NET-2
	"203.0.113.0/24",     // TEST-NET-3
	"240.0.0.0/4",        // reserved
	"255.255.255.255/32", // broadcast
	"64:ff9b::/96",       // NAT64 (can map to private IPv4)
	"64:ff9b:1::/48",     // local-use NAT64
	"2001:db8::/32",      // documentation
	"2002::/16",          // 6to4 (can embed private IPv4)
)

func mustPrefixes(cidrs ...string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(cidrs))
	for _, c := range cidrs {
		out = append(out, netip.MustParsePrefix(c))
	}
	return out
}

// IsPublicAddr reports whether addr is a globally routable unicast address.
func IsPublicAddr(addr netip.Addr) bool {
	addr = addr.Unmap() // treat ::ffff:10.0.0.1 as 10.0.0.1
	if !addr.IsValid() ||
		addr.IsLoopback() ||
		addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsInterfaceLocalMulticast() ||
		addr.IsMulticast() ||
		addr.IsUnspecified() {
		return false
	}
	for _, p := range blockedPrefixes {
		if p.Contains(addr) {
			return false
		}
	}
	return true
}

// ValidateURL checks that raw is an absolute http(s) URL without credentials
// and, unless private targets are allowed, that its host is not an obviously
// internal name or a non-public IP literal. DNS names are additionally
// checked at connect time by the dialer.
func (p Policy) ValidateURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("URL scheme must be http or https")
	}
	if u.Host == "" || u.Hostname() == "" {
		return nil, errors.New("URL must include a host")
	}
	if u.User != nil {
		return nil, errors.New("URL must not contain credentials")
	}
	if p.AllowPrivate {
		return u, nil
	}

	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if addr, err := netip.ParseAddr(host); err == nil {
		if !IsPublicAddr(addr) {
			return nil, ErrBlockedAddress
		}
		return u, nil
	}
	if host == "localhost" || !strings.Contains(host, ".") ||
		strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") ||
		strings.HasSuffix(host, ".internal") {
		return nil, ErrBlockedAddress
	}
	return u, nil
}

// control is a net.Dialer Control hook that rejects non-public destinations.
func (p Policy) control(_ string, address string, _ syscall.RawConn) error {
	if p.AllowPrivate {
		return nil
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrBlockedAddress, address)
	}
	addr, err := netip.ParseAddr(host)
	if err != nil || !IsPublicAddr(addr) {
		return fmt.Errorf("%w: %s", ErrBlockedAddress, host)
	}
	return nil
}

// Dialer returns a net.Dialer enforcing the policy.
func (p Policy) Dialer() *net.Dialer {
	return &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
		Control:   p.control,
	}
}

// NewHTTPClient returns an HTTP client enforcing the policy. It never uses an
// environment proxy (which would bypass the dialer check) and never follows
// redirects: callers observe the redirect response itself, and a redirect
// cannot be used to bounce a request to a disallowed host.
func (p Policy) NewHTTPClient(timeout time.Duration) *http.Client {
	dialer := p.Dialer()
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          50,
		MaxIdleConnsPerHost:   10,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: timeout,
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// IsBlocked reports whether err was caused by the policy rejecting a destination.
func IsBlocked(err error) bool {
	return errors.Is(err, ErrBlockedAddress)
}
