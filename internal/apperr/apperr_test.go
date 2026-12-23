package apperr

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestErrorEnvelopeJSON(t *testing.T) {
	e := New(CodeValInvalid, "field wajib").WithDetail("field", "name").WithCorrelation("corr-1")
	var parsed map[string]any
	if err := json.Unmarshal([]byte(e.Error()), &parsed); err != nil {
		t.Fatalf("Error() bukan JSON valid: %v (%s)", err, e.Error())
	}
	if parsed["code"] != CodeValInvalid {
		t.Errorf("code = %v", parsed["code"])
	}
	if parsed["message"] != "field wajib" {
		t.Errorf("message = %v", parsed["message"])
	}
	if parsed["correlation_id"] != "corr-1" {
		t.Errorf("correlation_id = %v", parsed["correlation_id"])
	}
	details, ok := parsed["details"].(map[string]any)
	if !ok || details["field"] != "name" {
		t.Errorf("details = %v", parsed["details"])
	}
}

func TestWithCorrelationDoesNotMutateOriginal(t *testing.T) {
	orig := New(CodeAppInternal, "x")
	derived := orig.WithCorrelation("abc")
	if orig.CorrelationID != "" {
		t.Fatalf("original termutasi: %q", orig.CorrelationID)
	}
	if derived.CorrelationID != "abc" {
		t.Fatalf("derived correlation = %q", derived.CorrelationID)
	}
}

func TestWithDetailDoesNotMutateOriginal(t *testing.T) {
	orig := New(CodeValInvalid, "x").WithDetail("a", 1)
	derived := orig.WithDetail("b", 2)
	if _, ok := orig.Details["b"]; ok {
		t.Fatal("original details termutasi")
	}
	if derived.Details["a"] != 1 || derived.Details["b"] != 2 {
		t.Fatalf("derived details = %v", derived.Details)
	}
}

func TestFromWrapsForeignError(t *testing.T) {
	cause := errors.New("boom")
	got := From(cause)
	if got.Code != CodeAppInternal {
		t.Fatalf("code = %q", got.Code)
	}
	if !errors.Is(got, cause) {
		t.Fatal("cause harus dapat di-unwrap")
	}
	if From(nil) != nil {
		t.Fatal("From(nil) harus nil")
	}
}

func TestFromKeepsExisting(t *testing.T) {
	orig := New(CodeDBError, "db")
	if From(orig) != orig {
		t.Fatal("From harus mengembalikan *Error yang sama")
	}
}

func TestNewCorrelationIDUnique(t *testing.T) {
	a, b := NewCorrelationID(), NewCorrelationID()
	if len(a) != 32 {
		t.Fatalf("panjang id = %d, want 32", len(a))
	}
	if a == b {
		t.Fatal("correlation id harus unik")
	}
}
