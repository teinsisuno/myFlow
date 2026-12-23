package auth

import (
	"strings"
	"testing"
)

func TestHashPasswordUsesArgon2idPHC(t *testing.T) {
	const password = "RahasiaSekali123!"

	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=3,p=4$") {
		t.Fatalf("hash bukan PHC argon2id dengan parameter yang ditetapkan: %q", hash)
	}
	if strings.Contains(hash, password) {
		t.Fatal("hash tidak boleh memuat password")
	}
	if parts := strings.Split(hash, "$"); len(parts) != 6 {
		t.Fatalf("format PHC harus 6 bagian, dapat %d: %q", len(parts), hash)
	}

	ok, err := VerifyPassword(hash, password)
	if err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	if !ok {
		t.Fatal("password benar harus terverifikasi")
	}

	ok, err = VerifyPassword(hash, "password-salah")
	if err != nil {
		t.Fatalf("VerifyPassword salah: %v", err)
	}
	if ok {
		t.Fatal("password salah tidak boleh terverifikasi")
	}
}

func TestHashPasswordUsesRandomSalt(t *testing.T) {
	a, err := HashPassword("sama-sama-123")
	if err != nil {
		t.Fatalf("HashPassword a: %v", err)
	}
	b, err := HashPassword("sama-sama-123")
	if err != nil {
		t.Fatalf("HashPassword b: %v", err)
	}
	if a == b {
		t.Fatal("hash dua password sama harus berbeda (salt acak)")
	}
	// Keduanya tetap memverifikasi password yang sama.
	for _, h := range []string{a, b} {
		ok, err := VerifyPassword(h, "sama-sama-123")
		if err != nil || !ok {
			t.Fatalf("VerifyPassword(%q) = %v, %v", h, ok, err)
		}
	}
}

func TestVerifyPasswordMalformed(t *testing.T) {
	cases := []string{
		"",
		"bukan-hash",
		"$argon2id$v=19$m=65536,t=3,p=4$hanyasalt",
		"$argon2id$v=19$m=abc,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaA",
		"$bcrypt$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaA",
		"$argon2id$v=19$m=65536,t=3,p=4$!!!bukanbase64!!!$aGFzaA",
	}
	for _, encoded := range cases {
		ok, err := VerifyPassword(encoded, "apapun")
		if err == nil {
			t.Errorf("VerifyPassword(%q) harus error untuk format rusak", encoded)
		}
		if ok {
			t.Errorf("VerifyPassword(%q) tidak boleh true", encoded)
		}
	}
}
