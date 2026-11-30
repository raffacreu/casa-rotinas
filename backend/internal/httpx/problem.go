// Package httpx holds the transport-level primitives: problem+json errors,
// request decoding, and the middleware chain.
package httpx

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
)

// Problem is an RFC 7807 error body (AGENTS.md R9).
type Problem struct {
	Type   string            `json:"type"`
	Title  string            `json:"title"`
	Status int               `json:"status"`
	Detail string            `json:"detail,omitempty"`
	Errors map[string]string `json:"errors,omitempty"`
}

// BadRequest is a client-side failure with optional per-field messages.
type BadRequest struct {
	Status int
	Detail string
	Fields map[string]string
}

func (e *BadRequest) Error() string { return e.Detail }

// NewBadRequest builds a 400 with field errors.
func NewBadRequest(detail string, fields map[string]string) *BadRequest {
	return &BadRequest{Status: http.StatusBadRequest, Detail: detail, Fields: fields}
}

// NewFieldError is shorthand for a single invalid field.
func NewFieldError(field, message string) *BadRequest {
	return NewBadRequest("dados inválidos", map[string]string{field: message})
}

// WriteProblem emits a problem+json response.
func WriteProblem(w http.ResponseWriter, _ *http.Request, status int, detail string) {
	writeProblem(w, status, detail, nil)
}

// WriteFieldProblem emits a problem+json response with field errors.
func WriteFieldProblem(w http.ResponseWriter, _ *http.Request, status int, detail string, fields map[string]string) {
	writeProblem(w, status, detail, fields)
}

func writeProblem(w http.ResponseWriter, status int, detail string, fields map[string]string) {
	w.Header().Set("Content-Type", "application/problem+json; charset=utf-8")
	w.WriteHeader(status)
	p := Problem{
		Type:   "about:blank",
		Title:  http.StatusText(status),
		Status: status,
		Detail: detail,
		Errors: fields,
	}
	_ = writeJSONValue(w, p)
}

// WriteBadRequest renders a *BadRequest and reports whether it handled the
// error. Handlers use it as:
//
//	if httpx.WriteBadRequest(w, r, err) { return }
func WriteBadRequest(w http.ResponseWriter, r *http.Request, err error) bool {
	var bad *BadRequest
	if !errors.As(err, &bad) {
		return false
	}
	status := bad.Status
	if status == 0 {
		status = http.StatusBadRequest
	}
	writeProblem(w, status, bad.Detail, bad.Fields)
	return true
}

// Internal logs the cause with the request id and returns an opaque 500.
func Internal(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	reqID := RequestIDFrom(r.Context())
	log.Error("request failed",
		slog.String("request_id", reqID),
		slog.String("method", r.Method),
		slog.String("path", r.URL.Path),
		slog.String("error", err.Error()),
	)
	writeProblem(w, http.StatusInternalServerError, "erro interno; tente novamente", nil)
}

// Unauthorized is the standard unauthenticated response.
func Unauthorized(w http.ResponseWriter, r *http.Request, detail string) {
	if detail == "" {
		detail = "autenticação necessária"
	}
	WriteProblem(w, r, http.StatusUnauthorized, detail)
}

// Forbidden is the standard authorization failure.
func Forbidden(w http.ResponseWriter, r *http.Request, detail string) {
	if detail == "" {
		detail = "sem permissão para esta ação"
	}
	WriteProblem(w, r, http.StatusForbidden, detail)
}

// NotFound is the standard missing-resource response. It is also used when a
// resource belongs to another household, so existence never leaks (R1).
func NotFound(w http.ResponseWriter, r *http.Request) {
	WriteProblem(w, r, http.StatusNotFound, "recurso não encontrado")
}

// Conflict is the standard state conflict response.
func Conflict(w http.ResponseWriter, r *http.Request, detail string) {
	WriteProblem(w, r, http.StatusConflict, detail)
}

// Validate accumulates field-level messages.
type Validate map[string]string

// Add records a message when the condition fails.
func (v Validate) Add(field, message string, failed bool) {
	if failed {
		v[field] = message
	}
}

// Err returns a *BadRequest when anything was recorded.
func (v Validate) Err() error {
	if len(v) == 0 {
		return nil
	}
	return NewBadRequest("dados inválidos", v)
}

// String renders the problem for logs.
func (p Problem) String() string {
	return fmt.Sprintf("%s (%d)", p.Title, p.Status)
}
