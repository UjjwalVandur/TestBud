// Package domainverify proves that a TestBud project controls a target host
// before TestBud sends test traffic (including security probes) to it.
//
// A host is verified when either:
//   - DNS: a TXT record at "_testbud-verify.<host>" contains "testbud-verify=<token>", or
//   - HTTP: "https://<host>/.well-known/testbud-verify.txt" returns 200 with the token as body.
package domainverify

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/UjjwalVandur/TestBud/internal/netguard"
)

const (
	dnsLabel      = "_testbud-verify"
	recordPrefix  = "testbud-verify="
	WellKnownPath = "/.well-known/testbud-verify.txt"
	maxBodyBytes  = 1024
)

// RecordName is the DNS name that must hold the TXT record for host.
func RecordName(host string) string { return dnsLabel + "." + host }

// RecordValue is the TXT record value proving ownership with token.
func RecordValue(token string) string { return recordPrefix + token }

// WellKnownURL is the URL that may alternatively serve the token.
func WellKnownURL(host string) string { return "https://" + host + WellKnownPath }

// TXTResolver is satisfied by *net.Resolver.
type TXTResolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
}

// Verifier checks DNS and HTTP proofs of ownership.
type Verifier struct {
	resolver TXTResolver
	client   *http.Client
	scheme   string // "https" in production; tests may use "http"
}

// New returns a Verifier whose HTTP check obeys the network policy.
func New(policy netguard.Policy) *Verifier {
	return &Verifier{
		resolver: net.DefaultResolver,
		client:   policy.NewHTTPClient(10 * time.Second),
		scheme:   "https",
	}
}

// Verify returns nil if host proves ownership with token by either method.
// The returned error describes what was checked and is safe to show to users.
func (v *Verifier) Verify(ctx context.Context, host, token string) error {
	if host == "" || token == "" {
		return errors.New("host and token are required")
	}
	if v.checkDNS(ctx, host, token) || v.checkHTTP(ctx, host, token) {
		return nil
	}
	return fmt.Errorf("no TXT record %q with value %q was found, and %s did not return the token",
		RecordName(host), RecordValue(token), v.scheme+"://"+host+WellKnownPath)
}

func (v *Verifier) checkDNS(ctx context.Context, host, token string) bool {
	if v.resolver == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	records, err := v.resolver.LookupTXT(ctx, RecordName(host))
	if err != nil {
		return false
	}
	want := RecordValue(token)
	for _, r := range records {
		if strings.TrimSpace(r) == want {
			return true
		}
	}
	return false
}

func (v *Verifier) checkHTTP(ctx context.Context, host, token string) bool {
	if v.client == nil {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.scheme+"://"+host+WellKnownPath, nil)
	if err != nil {
		return false
	}
	resp, err := v.client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return false
	}
	got := strings.TrimSpace(string(body))
	return got == token || got == RecordValue(token)
}
