package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

const maxBodyBytes = 1 << 20 // 1 MB (R10)

// WriteJSON encodes v with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = writeJSONValue(w, v)
}

func writeJSONValue(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// BindInto decodes the JSON request body into dst, rejecting unknown fields and
// oversized payloads. The returned error is a *BadRequest.
func BindInto(w http.ResponseWriter, r *http.Request, dst any) error {
	if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(ct, "application/json") {
		return &BadRequest{Status: http.StatusUnsupportedMediaType, Detail: "Content-Type deve ser application/json"}
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return &BadRequest{Status: http.StatusRequestEntityTooLarge, Detail: "corpo da requisição muito grande"}
		}
		if errors.Is(err, io.EOF) {
			return NewBadRequest("corpo da requisição vazio", nil)
		}
		return NewBadRequest("corpo da requisição inválido: "+err.Error(), nil)
	}

	if dec.More() {
		return NewBadRequest("corpo da requisição deve conter um único objeto JSON", nil)
	}

	return nil
}

// Bind is the generic form of BindInto.
func Bind[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var v T
	err := BindInto(w, r, &v)
	return v, err
}
