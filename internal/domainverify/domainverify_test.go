package domainverify

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/UjjwalVandur/TestBud/internal/netguard"
)

type fakeResolver map[string][]string

func (f fakeResolver) LookupTXT(_ context.Context, name string) ([]string, error) {
	if recs, ok := f[name]; ok {
		return recs, nil
	}
	return nil, errors.New("no such host")
}

func TestVerify_DNS(t *testing.T) {
	v := &Verifier{resolver: fakeResolver{
		"_testbud-verify.api.example.com": {"v=spf1 -all", "testbud-verify=tok123"},
	}}
	if err := v.Verify(context.Background(), "api.example.com", "tok123"); err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if err := v.Verify(context.Background(), "api.example.com", "other"); err == nil {
		t.Fatal("Verify() with wrong token succeeded")
	}
}

func TestVerify_HTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == WellKnownPath {
			_, _ = w.Write([]byte("tok123\n"))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")

	v := &Verifier{
		resolver: fakeResolver{},
		client:   netguard.Policy{AllowPrivate: true}.NewHTTPClient(2 * time.Second),
		scheme:   "http",
	}
	if err := v.Verify(context.Background(), host, "tok123"); err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	err := v.Verify(context.Background(), host, "nope")
	if err == nil || !strings.Contains(err.Error(), RecordName(host)) {
		t.Fatalf("Verify() error = %v, want message naming the expected TXT record", err)
	}
}

func TestVerify_HTTPRespectsNetworkPolicy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("tok123"))
	}))
	defer srv.Close()

	v := &Verifier{
		resolver: fakeResolver{},
		client:   netguard.Policy{}.NewHTTPClient(2 * time.Second),
		scheme:   "http",
	}
	if err := v.Verify(context.Background(), strings.TrimPrefix(srv.URL, "http://"), "tok123"); err == nil {
		t.Fatal("strict policy must not let verification reach a loopback server")
	}
}
