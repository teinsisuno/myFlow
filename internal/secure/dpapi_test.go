package secure

import (
	"bytes"
	"testing"
)

func TestProtectUnprotectRoundTrip(t *testing.T) {
	plain := []byte("token-sesi-rahasia-0123456789abcdef")

	blob, err := Protect(plain)
	if err != nil {
		t.Fatalf("Protect: %v", err)
	}
	if len(blob) == 0 {
		t.Fatal("blob kosong")
	}
	if bytes.Contains(blob, plain) {
		t.Fatal("blob DPAPI tidak boleh memuat plaintext")
	}

	got, err := Unprotect(blob)
	if err != nil {
		t.Fatalf("Unprotect: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("hasil Unprotect = %q, want %q", got, plain)
	}
}

func TestProtectRandomized(t *testing.T) {
	plain := []byte("nilai-yang-sama")
	a, err := Protect(plain)
	if err != nil {
		t.Fatalf("Protect a: %v", err)
	}
	b, err := Protect(plain)
	if err != nil {
		t.Fatalf("Protect b: %v", err)
	}
	if bytes.Equal(a, b) {
		t.Fatal("DPAPI harus menghasilkan ciphertext berbeda untuk plaintext sama")
	}
}

func TestProtectEmptyRejected(t *testing.T) {
	if _, err := Protect(nil); err == nil {
		t.Fatal("Protect(nil) harus error")
	}
	if _, err := Protect([]byte{}); err == nil {
		t.Fatal("Protect([]byte{}) harus error")
	}
}

func TestUnprotectInvalidData(t *testing.T) {
	for _, blob := range [][]byte{nil, {}, []byte("bukan data dpapi")} {
		if _, err := Unprotect(blob); err == nil {
			t.Errorf("Unprotect(%q) harus error", blob)
		}
	}
}

func TestUnprotectTamperedBlob(t *testing.T) {
	blob, err := Protect([]byte("data-penting"))
	if err != nil {
		t.Fatalf("Protect: %v", err)
	}
	tampered := append([]byte(nil), blob...)
	tampered[len(tampered)-1] ^= 0xff
	if _, err := Unprotect(tampered); err == nil {
		t.Fatal("blob yang diubah harus gagal didekripsi")
	}
}
