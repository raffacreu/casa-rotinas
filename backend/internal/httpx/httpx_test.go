package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidateCollectsAndRethrows(t *testing.T) {
	v := Validate{}
	v.Add("email", "inválido", true)
	v.Add("name", "obrigatório", false)

	err := v.Err()
	if err == nil {
		t.Fatal("expected an error")
	}

	bad, ok := err.(*BadRequest)
	if !ok {
		t.Fatalf("expected *BadRequest, got %T", err)
	}
	if len(bad.Fields) != 1 || bad.Fields["email"] != "inválido" {
		t.Fatalf("unexpected fields: %#v", bad.Fields)
	}
}

func TestValidateEmptyReturnsNil(t *testing.T) {
	v := Validate{}
	v.Add("email", "x", false)
	if err := v.Err(); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}

func TestWriteProblemSetsContentType(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteProblem(rec, httptest.NewRequest(http.MethodGet, "/x", nil), http.StatusTeapot, "nope")

	if rec.Code != http.StatusTeapot {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("content type = %q", ct)
	}
	if !strings.Contains(rec.Body.String(), `"status":418`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestCSRFBlocksMutatingRequestsWithoutHeader(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	handler := CSRF(next)

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(method, "/api/v1/x", nil))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s without header: status = %d, want 403", method, rec.Code)
		}
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/x", nil)
	req.Header.Set(CSRFHeader, CSRFValue)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("POST with header: status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/x", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("GET must not require the CSRF header, got %d", rec.Code)
	}
}
