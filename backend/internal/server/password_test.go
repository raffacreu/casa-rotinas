package server_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestChangePasswordFlow(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	wrong := call(t, h, http.MethodPost, "/api/v1/auth/password", map[string]string{
		"current_password": "senha-errada",
		"new_password":     "nova-senha-123",
	}, cookie, true)
	mustStatus(t, wrong, http.StatusBadRequest)
	if problem := decode[problemJSON](t, wrong); problem.Errors["current_password"] == "" {
		t.Fatalf("expected current_password error, got %#v", problem.Errors)
	}

	short := call(t, h, http.MethodPost, "/api/v1/auth/password", map[string]string{
		"current_password": "senha-forte-123",
		"new_password":     "curta",
	}, cookie, true)
	mustStatus(t, short, http.StatusBadRequest)
	if problem := decode[problemJSON](t, short); problem.Errors["new_password"] == "" {
		t.Fatalf("expected new_password error, got %#v", problem.Errors)
	}

	changed := call(t, h, http.MethodPost, "/api/v1/auth/password", map[string]string{
		"current_password": "senha-forte-123",
		"new_password":     "nova-senha-123",
	}, cookie, true)
	mustStatus(t, changed, http.StatusNoContent)

	old := call(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "ana@example.com",
		"password": "senha-forte-123",
	}, nil, true)
	mustStatus(t, old, http.StatusUnauthorized)

	fresh := call(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "ana@example.com",
		"password": "nova-senha-123",
	}, nil, true)
	mustStatus(t, fresh, http.StatusOK)
}

func TestChangePasswordKeepsTheCallerSession(t *testing.T) {
	h := newHandler(t)
	owner := setupOwner(t, h)
	other := loginAs(t, h, "ana@example.com", "senha-forte-123")

	changed := call(t, h, http.MethodPost, "/api/v1/auth/password", map[string]string{
		"current_password": "senha-forte-123",
		"new_password":     "nova-senha-123",
	}, owner, true)
	mustStatus(t, changed, http.StatusNoContent)

	mustStatus(t, call(t, h, http.MethodGet, "/api/v1/me", nil, owner, true), http.StatusOK)
	mustStatus(t, call(t, h, http.MethodGet, "/api/v1/me", nil, other, true), http.StatusUnauthorized)
}

func TestOwnerResetsMemberPassword(t *testing.T) {
	h := newHandler(t)
	owner := setupOwner(t, h)
	member := joinHousehold(t, h, owner, "bia@example.com", "Bia")

	mustStatus(t, call(t, h, http.MethodGet, "/api/v1/me", nil, member, true), http.StatusOK)

	household := decode[householdResponse](t, call(t, h, http.MethodGet, "/api/v1/household", nil, owner, true))
	var memberID string
	for _, candidate := range household.Members {
		if candidate.Email == "bia@example.com" {
			memberID = candidate.ID
		}
	}
	if memberID == "" {
		t.Fatalf("member not found in %#v", household.Members)
	}

	rec := call(t, h, http.MethodPost, "/api/v1/members/"+memberID+"/password", nil, owner, true)
	mustStatus(t, rec, http.StatusOK)

	reset := decode[map[string]string](t, rec)
	if reset["email"] != "bia@example.com" {
		t.Fatalf("reset email = %q", reset["email"])
	}
	if len(reset["password"]) < 12 {
		t.Fatalf("generated password is too short: %q", reset["password"])
	}
	if strings.Count(reset["password"], "-") != 2 {
		t.Fatalf("generated password should be grouped: %q", reset["password"])
	}

	// The member is logged out and the generated password is the only way back in.
	mustStatus(t, call(t, h, http.MethodGet, "/api/v1/me", nil, member, true), http.StatusUnauthorized)

	old := call(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "bia@example.com",
		"password": "senha-forte-123",
	}, nil, true)
	mustStatus(t, old, http.StatusUnauthorized)

	fresh := call(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "bia@example.com",
		"password": reset["password"],
	}, nil, true)
	mustStatus(t, fresh, http.StatusOK)
}

func TestResetMemberPasswordGuards(t *testing.T) {
	h, pool := newHandlerWithPool(t)
	owner := setupOwner(t, h)
	member := joinHousehold(t, h, owner, "bia@example.com", "Bia")

	me := decode[sessionJSON](t, call(t, h, http.MethodGet, "/api/v1/me", nil, owner, true))
	household := decode[householdResponse](t, call(t, h, http.MethodGet, "/api/v1/household", nil, owner, true))

	var memberID string
	for _, candidate := range household.Members {
		if candidate.Email == "bia@example.com" {
			memberID = candidate.ID
		}
	}

	// A regular member cannot reset anyone.
	rec := call(t, h, http.MethodPost, "/api/v1/members/"+me.User.ID+"/password", nil, member, true)
	mustStatus(t, rec, http.StatusForbidden)

	// The owner cannot use this route for their own account.
	rec = call(t, h, http.MethodPost, "/api/v1/members/"+me.User.ID+"/password", nil, owner, true)
	mustStatus(t, rec, http.StatusBadRequest)

	// A member of another household does not exist from this household's view.
	foreign := seedHouseholdUser(t, pool, "outra@example.com")
	rec = call(t, h, http.MethodPost, "/api/v1/members/"+foreign.ID.String()+"/password", nil, owner, true)
	mustStatus(t, rec, http.StatusNotFound)

	rec = call(t, h, http.MethodPost, "/api/v1/members/not-a-uuid/password", nil, owner, true)
	mustStatus(t, rec, http.StatusNotFound)

	rec = call(t, h, http.MethodPost, "/api/v1/members/"+memberID+"/password", nil, nil, true)
	mustStatus(t, rec, http.StatusUnauthorized)

	// The owner's own password still works: the guards changed nothing.
	mustStatus(t, call(t, h, http.MethodGet, "/api/v1/me", nil, owner, true), http.StatusOK)
}

func TestChangePasswordRequiresAuthentication(t *testing.T) {
	h := newHandler(t)

	rec := call(t, h, http.MethodPost, "/api/v1/auth/password", map[string]string{
		"current_password": "senha-forte-123",
		"new_password":     "nova-senha-123",
	}, nil, true)
	mustStatus(t, rec, http.StatusUnauthorized)
}
