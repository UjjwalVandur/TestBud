package apikey

import (
	"strings"
	"testing"
)

func TestGenerate(t *testing.T) {
	a, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	b, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	if a.Plaintext == b.Plaintext {
		t.Fatal("two generated keys must differ")
	}
	if !strings.HasPrefix(a.Plaintext, Prefix) || len(a.Plaintext) != len(Prefix)+48 {
		t.Fatalf("unexpected key format %q", a.Plaintext)
	}
	if a.DisplayPrefix != a.Plaintext[:DisplayPrefixLen] {
		t.Fatalf("display prefix = %q", a.DisplayPrefix)
	}
	if a.Hash != Hash(a.Plaintext) || len(a.Hash) != 64 {
		t.Fatalf("hash mismatch or wrong length: %q", a.Hash)
	}
	if strings.Contains(a.Hash, a.Plaintext) {
		t.Fatal("hash must not contain plaintext")
	}
}

func TestHashMatchesPostgresSHA256(t *testing.T) {
	// Must match encode(sha256(convert_to(key,'UTF8')),'hex') used in migration 00004.
	const want = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	if got := Hash("hello"); got != want {
		t.Fatalf("Hash(hello) = %s, want %s", got, want)
	}
}
