package server_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kraven_pedra/casa-rotinas/internal/httpx"
	"github.com/kraven_pedra/casa-rotinas/internal/server"
	"github.com/kraven_pedra/casa-rotinas/internal/testutil"
)

type userJSON struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
}

type householdJSON struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Timezone string `json:"timezone"`
}

type sessionJSON struct {
	User      userJSON      `json:"user"`
	Household householdJSON `json:"household"`
	Role      string        `json:"role"`
}

type problemJSON struct {
	Title  string            `json:"title"`
	Status int               `json:"status"`
	Detail string            `json:"detail"`
	Errors map[string]string `json:"errors"`
}

type inviteJSON struct {
	URL       string `json:"invite_url"`
	Email     string `json:"email"`
	ExpiresAt string `json:"expires_at"`
}

type memberJSON struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

type householdResponse struct {
	Household householdJSON `json:"household"`
	Members   []memberJSON  `json:"members"`
}

const baseURL = "http://localhost:8080"

// testClock keeps task and occurrence assertions deterministic. It is a Monday
// in Sao Paulo.
var testClock = time.Date(2026, 11, 30, 15, 0, 0, 0, time.UTC)

func newHandlerWithPool(t *testing.T) (http.Handler, *pgxpool.Pool) {
	t.Helper()
	pool := testutil.Pool(t)
	handler := server.New(server.Deps{
		Pool:          pool,
		Log:           slog.New(slog.NewTextHandler(io.Discard, nil)),
		BaseURL:       baseURL,
		InviteTTL:     time.Hour,
		SecureCookies: false,
		Now:           func() time.Time { return testClock },
	})
	return handler, pool
}

func newHandler(t *testing.T) http.Handler {
	t.Helper()
	handler, _ := newHandlerWithPool(t)
	return handler
}

func call(t *testing.T, h http.Handler, method, path string, body any, cookie *http.Cookie, withCSRF bool) *httptest.ResponseRecorder {
	t.Helper()

	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}

	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if withCSRF {
		req.Header.Set(httpx.CSRFHeader, httpx.CSRFValue)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

func mustStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, want, rec.Body.String())
	}
}

func sid(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == "sid" {
			return c
		}
	}
	t.Fatal("session cookie not set")
	return nil
}

func setupOwner(t *testing.T, h http.Handler) *http.Cookie {
	t.Helper()
	rec := call(t, h, http.MethodPost, "/api/v1/setup", map[string]string{
		"household_name": "Casa Pedra",
		"display_name":   "Ana",
		"email":          "Ana@Example.com",
		"password":       "senha-forte-123",
	}, nil, true)
	mustStatus(t, rec, http.StatusCreated)
	return sid(t, rec)
}

func TestHealth(t *testing.T) {
	h := newHandler(t)
	rec := call(t, h, http.MethodGet, "/api/v1/health", nil, nil, true)
	mustStatus(t, rec, http.StatusOK)

	body := decode[map[string]string](t, rec)
	if body["status"] != "ok" || body["db"] != "ok" {
		t.Fatalf("unexpected health body: %#v", body)
	}
}

func TestSetupCreatesHouseholdAndSession(t *testing.T) {
	h := newHandler(t)

	rec := call(t, h, http.MethodPost, "/api/v1/setup", map[string]string{
		"household_name": "Casa Pedra",
		"display_name":   "Ana",
		"email":          "Ana@Example.com",
		"password":       "senha-forte-123",
	}, nil, true)
	mustStatus(t, rec, http.StatusCreated)

	body := decode[sessionJSON](t, rec)
	if body.Role != "owner" {
		t.Fatalf("role = %q, want owner", body.Role)
	}
	if body.User.Email != "ana@example.com" {
		t.Fatalf("email = %q, want lowercase", body.User.Email)
	}
	if body.Household.Name != "Casa Pedra" || body.Household.Timezone != "America/Sao_Paulo" {
		t.Fatalf("unexpected household: %#v", body.Household)
	}

	cookie := sid(t, rec)
	me := call(t, h, http.MethodGet, "/api/v1/me", nil, cookie, true)
	mustStatus(t, me, http.StatusOK)

	meBody := decode[sessionJSON](t, me)
	if meBody.User.ID != body.User.ID {
		t.Fatalf("me returned a different user")
	}
}

func TestSetupStatusReflectsInstanceState(t *testing.T) {
	h := newHandler(t)

	fresh := call(t, h, http.MethodGet, "/api/v1/setup", nil, nil, true)
	mustStatus(t, fresh, http.StatusOK)
	if body := decode[map[string]bool](t, fresh); !body["needs_setup"] {
		t.Fatal("fresh instance must report needs_setup=true")
	}

	setupOwner(t, h)

	after := call(t, h, http.MethodGet, "/api/v1/setup", nil, nil, true)
	mustStatus(t, after, http.StatusOK)
	if body := decode[map[string]bool](t, after); body["needs_setup"] {
		t.Fatal("configured instance must report needs_setup=false")
	}
}

func TestSetupRejectsWeakPassword(t *testing.T) {
	h := newHandler(t)

	rec := call(t, h, http.MethodPost, "/api/v1/setup", map[string]string{
		"household_name": "Casa",
		"display_name":   "Ana",
		"email":          "ana@example.com",
		"password":       "123",
	}, nil, true)
	mustStatus(t, rec, http.StatusBadRequest)

	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("content type = %q", ct)
	}
	body := decode[problemJSON](t, rec)
	if body.Errors["password"] == "" {
		t.Fatalf("expected a password error, got %#v", body.Errors)
	}
}

func TestSetupTwiceConflicts(t *testing.T) {
	h := newHandler(t)
	setupOwner(t, h)

	rec := call(t, h, http.MethodPost, "/api/v1/setup", map[string]string{
		"household_name": "Outra",
		"display_name":   "Bia",
		"email":          "bia@example.com",
		"password":       "senha-forte-123",
	}, nil, true)
	mustStatus(t, rec, http.StatusConflict)
}

func TestLoginFailuresAreIndistinguishable(t *testing.T) {
	h := newHandler(t)
	setupOwner(t, h)

	wrongPassword := call(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email": "ana@example.com", "password": "errada",
	}, nil, true)
	mustStatus(t, wrongPassword, http.StatusUnauthorized)

	unknownEmail := call(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email": "ninguem@example.com", "password": "errada",
	}, nil, true)
	mustStatus(t, unknownEmail, http.StatusUnauthorized)

	a := decode[problemJSON](t, wrongPassword)
	b := decode[problemJSON](t, unknownEmail)
	if a.Detail != b.Detail {
		t.Fatalf("login failures leak information: %q vs %q", a.Detail, b.Detail)
	}

	ok := call(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email": "ana@example.com", "password": "senha-forte-123",
	}, nil, true)
	mustStatus(t, ok, http.StatusOK)
	if sid(t, ok) == nil {
		t.Fatal("login did not set a session cookie")
	}
}

func TestCSRFRequiredOnMutations(t *testing.T) {
	h := newHandler(t)

	rec := call(t, h, http.MethodPost, "/api/v1/setup", map[string]string{
		"household_name": "Casa", "display_name": "Ana",
		"email": "ana@example.com", "password": "senha-forte-123",
	}, nil, false)
	mustStatus(t, rec, http.StatusForbidden)

	// The same request with the header succeeds, proving it was the header.
	rec = call(t, h, http.MethodPost, "/api/v1/setup", map[string]string{
		"household_name": "Casa", "display_name": "Ana",
		"email": "ana@example.com", "password": "senha-forte-123",
	}, nil, true)
	mustStatus(t, rec, http.StatusCreated)
}

func TestUnauthenticatedRequestIsRejected(t *testing.T) {
	h := newHandler(t)
	setupOwner(t, h)

	for _, path := range []string{"/api/v1/me", "/api/v1/household"} {
		rec := call(t, h, http.MethodGet, path, nil, nil, true)
		mustStatus(t, rec, http.StatusUnauthorized)

		invalid := call(t, h, http.MethodGet, path, nil, &http.Cookie{Name: "sid", Value: "forged"}, true)
		mustStatus(t, invalid, http.StatusUnauthorized)
	}
}

func TestInvitationFlow(t *testing.T) {
	h := newHandler(t)
	owner := setupOwner(t, h)

	created := call(t, h, http.MethodPost, "/api/v1/invitations",
		map[string]string{"email": "Bia@Example.com"}, owner, true)
	mustStatus(t, created, http.StatusCreated)

	invite := decode[inviteJSON](t, created)

	if invite.Email != "bia@example.com" {
		t.Fatalf("invite email = %q", invite.Email)
	}
	if !strings.HasPrefix(invite.URL, baseURL+"/invite/") {
		t.Fatalf("invite url = %q", invite.URL)
	}
	token := invite.URL[strings.LastIndex(invite.URL, "/")+1:]

	preview := call(t, h, http.MethodGet, "/api/v1/invitations/"+token, nil, nil, true)
	mustStatus(t, preview, http.StatusOK)
	previewBody := decode[map[string]string](t, preview)
	if previewBody["household_name"] != "Casa Pedra" || previewBody["invited_by_name"] != "Ana" {
		t.Fatalf("unexpected preview: %#v", previewBody)
	}

	accepted := call(t, h, http.MethodPost, "/api/v1/invitations/"+token+"/accept",
		map[string]string{"display_name": "Bia", "password": "outra-senha-123"}, nil, true)
	mustStatus(t, accepted, http.StatusOK)

	member := decode[sessionJSON](t, accepted)
	if member.Role != "member" {
		t.Fatalf("role = %q, want member", member.Role)
	}
	if member.Household.Name != "Casa Pedra" {
		t.Fatalf("member joined the wrong household: %#v", member.Household)
	}

	me := call(t, h, http.MethodGet, "/api/v1/me", nil, sid(t, accepted), true)
	mustStatus(t, me, http.StatusOK)

	// The token is single use.
	reused := call(t, h, http.MethodPost, "/api/v1/invitations/"+token+"/accept",
		map[string]string{"display_name": "Bia", "password": "outra-senha-123"}, nil, true)
	mustStatus(t, reused, http.StatusGone)

	// Inviting an existing member is a conflict, not a silent no-op.
	duplicate := call(t, h, http.MethodPost, "/api/v1/invitations",
		map[string]string{"email": "bia@example.com"}, owner, true)
	mustStatus(t, duplicate, http.StatusConflict)
}

func TestHouseholdMembersAndUpdate(t *testing.T) {
	h := newHandler(t)
	owner := setupOwner(t, h)

	created := call(t, h, http.MethodPost, "/api/v1/invitations",
		map[string]string{"email": "bia@example.com"}, owner, true)
	mustStatus(t, created, http.StatusCreated)
	invite := decode[inviteJSON](t, created)
	token := invite.URL[strings.LastIndex(invite.URL, "/")+1:]

	accepted := call(t, h, http.MethodPost, "/api/v1/invitations/"+token+"/accept",
		map[string]string{"display_name": "Bia", "password": "outra-senha-123"}, nil, true)
	mustStatus(t, accepted, http.StatusOK)
	member := sid(t, accepted)

	got := call(t, h, http.MethodGet, "/api/v1/household", nil, owner, true)
	mustStatus(t, got, http.StatusOK)
	household := decode[householdResponse](t, got)

	if len(household.Members) != 2 {
		t.Fatalf("members = %d, want 2", len(household.Members))
	}
	roles := household.Members[0].Role + "," + household.Members[1].Role
	if roles != "owner,member" {
		t.Fatalf("roles = %q, want owner,member", roles)
	}

	// A member can also see and update the household.
	got = call(t, h, http.MethodGet, "/api/v1/household", nil, member, true)
	mustStatus(t, got, http.StatusOK)

	patched := call(t, h, http.MethodPatch, "/api/v1/household",
		map[string]string{"name": "Casa Nova", "timezone": "Europe/Lisbon"}, member, true)
	mustStatus(t, patched, http.StatusOK)
	patchedBody := decode[householdJSON](t, patched)
	if patchedBody.Name != "Casa Nova" || patchedBody.Timezone != "Europe/Lisbon" {
		t.Fatalf("patch did not apply: %#v", patchedBody)
	}

	invalid := call(t, h, http.MethodPatch, "/api/v1/household",
		map[string]string{"timezone": "Marte/Base"}, owner, true)
	mustStatus(t, invalid, http.StatusBadRequest)
	if decode[problemJSON](t, invalid).Errors["timezone"] == "" {
		t.Fatal("expected a timezone field error")
	}
}

func TestLogoutRevokesSession(t *testing.T) {
	h := newHandler(t)
	owner := setupOwner(t, h)

	rec := call(t, h, http.MethodPost, "/api/v1/auth/logout", nil, owner, true)
	mustStatus(t, rec, http.StatusNoContent)

	after := call(t, h, http.MethodGet, "/api/v1/me", nil, owner, true)
	mustStatus(t, after, http.StatusUnauthorized)
}

func TestUnknownAPIPathReturnsProblem(t *testing.T) {
	h := newHandler(t)

	rec := call(t, h, http.MethodGet, "/api/v1/does-not-exist", nil, nil, true)
	mustStatus(t, rec, http.StatusNotFound)
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("content type = %q", ct)
	}
}

func TestResponsesNeverLeakSecrets(t *testing.T) {
	h := newHandler(t)
	owner := setupOwner(t, h)

	recs := []*httptest.ResponseRecorder{
		call(t, h, http.MethodGet, "/api/v1/me", nil, owner, true),
		call(t, h, http.MethodGet, "/api/v1/household", nil, owner, true),
		call(t, h, http.MethodPost, "/api/v1/invitations", map[string]string{"email": "x@example.com"}, owner, true),
	}

	forbidden := []string{"password_hash", "token_hash", "argon2id"}
	for _, rec := range recs {
		body := strings.ToLower(rec.Body.String())
		for _, needle := range forbidden {
			if strings.Contains(body, needle) {
				t.Fatalf("response leaked %q: %s", needle, rec.Body.String())
			}
		}
	}
}
