package netguard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestIsPublicAddr(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254",
		"0.0.0.0", "100.64.0.1", "224.0.0.1", "255.255.255.255", "198.18.0.1",
		"::1", "::", "fe80::1", "fc00::1", "fd12:3456::1", "::ffff:10.0.0.1",
		"::ffff:127.0.0.1", "64:ff9b::a00:1", "2001:db8::1",
	}
	for _, s := range blocked {
		if IsPublicAddr(netip.MustParseAddr(s)) {
			t.Errorf("IsPublicAddr(%s) = true, want false", s)
		}
	}
	public := []string{"8.8.8.8", "1.1.1.1", "93.184.216.34", "2606:4700:4700::1111", "::ffff:8.8.8.8"}
	for _, s := range public {
		if !IsPublicAddr(netip.MustParseAddr(s)) {
			t.Errorf("IsPublicAddr(%s) = false, want true", s)
		}
	}
}

func TestValidateURL_Strict(t *testing.T) {
	p := Policy{}
	bad := []string{
		"ftp://example.com", "example.com", "http://", "http://user:pass@example.com",
		"http://localhost:8080", "http://127.0.0.1", "http://169.254.169.254/latest/meta-data",
		"http://[::1]:80", "http://10.0.0.5", "http://mock-target:8090", "http://api.internal",
		"http://printer.local", "http://foo.localhost",
	}
	for _, raw := range bad {
		if _, err := p.ValidateURL(raw); err == nil {
			t.Errorf("ValidateURL(%q) = nil error, want rejection", raw)
		}
	}
	good := []string{"https://api.example.com", "http://api.example.com:8080/v1", "https://8.8.8.8"}
	for _, raw := range good {
		if _, err := p.ValidateURL(raw); err != nil {
			t.Errorf("ValidateURL(%q) error = %v", raw, err)
		}
	}
}

func TestValidateURL_AllowPrivate(t *testing.T) {
	p := Policy{AllowPrivate: true}
	for _, raw := range []string{"http://localhost:8080", "http://mock-target:8090", "http://10.0.0.5"} {
		if _, err := p.ValidateURL(raw); err != nil {
			t.Errorf("ValidateURL(%q) error = %v", raw, err)
		}
	}
	if _, err := p.ValidateURL("file:///etc/passwd"); err == nil {
		t.Error("scheme must still be enforced when private targets are allowed")
	}
}

func TestHTTPClient_BlocksLoopbackAtDialTime(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	strict := Policy{}.NewHTTPClient(2 * time.Second)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	resp, err := strict.Do(req)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("strict client reached loopback server")
	}
	if !IsBlocked(err) {
		t.Fatalf("err = %v, want blocked", err)
	}

	permissive := Policy{AllowPrivate: true}.NewHTTPClient(2 * time.Second)
	resp, err = permissive.Do(req.Clone(context.Background()))
	if err != nil {
		t.Fatalf("permissive client error = %v", err)
	}
	_ = resp.Body.Close()
}

func TestHTTPClient_DoesNotFollowRedirects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/end", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := Policy{AllowPrivate: true}.NewHTTPClient(2 * time.Second)
	resp, err := client.Get(srv.URL + "/start")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, want 302 (redirect must not be followed)", resp.StatusCode)
	}
}
