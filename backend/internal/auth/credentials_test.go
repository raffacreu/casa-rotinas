package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kraven_pedra/casa-rotinas/internal/db"
	"github.com/kraven_pedra/casa-rotinas/internal/testutil"
)

func TestPasswordProblem(t *testing.T) {
	cases := []struct {
		password string
		want     string
	}{
		{"", "mínimo de 8 caracteres"},
		{"curta", "mínimo de 8 caracteres"},
		{"senha-boa-123", ""},
		{strings.Repeat("a", 129), "máximo de 128 caracteres"},
	}

	for _, tc := range cases {
		if got := PasswordProblem(tc.password); got != tc.want {
			t.Errorf("PasswordProblem(%q) = %q, want %q", tc.password, got, tc.want)
		}
	}
}

func TestTemporaryPassword(t *testing.T) {
	seen := make(map[string]bool)

	for i := 0; i < 50; i++ {
		password, err := temporaryPassword()
		if err != nil {
			t.Fatalf("temporaryPassword: %v", err)
		}

		// Three groups of four, e.g. "k7m2-q9vx-3ftr".
		if len(password) != 14 || strings.Count(password, "-") != 2 {
			t.Fatalf("unexpected format: %q", password)
		}
		for _, char := range strings.ReplaceAll(password, "-", "") {
			if !strings.ContainsRune(temporaryPasswordAlphabet, char) {
				t.Fatalf("character %q is not in the alphabet: %q", char, password)
			}
		}
		if seen[password] {
			t.Fatalf("duplicated password: %q", password)
		}
		seen[password] = true

		if problem := PasswordProblem(password); problem != "" {
			t.Fatalf("generated password breaks the policy: %q (%s)", password, problem)
		}
	}
}

func TestResetPasswordByEmail(t *testing.T) {
	pool := testutil.Pool(t)
	q := db.New(pool)
	ctx := context.Background()

	oldHash, err := HashPassword("senha-antiga-123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	user, err := q.CreateUser(ctx, db.CreateUserParams{
		ID:           uuid.Must(uuid.NewV7()),
		Email:        "ana@example.com",
		PasswordHash: oldHash,
		DisplayName:  "Ana",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	for i := 0; i < 2; i++ {
		if _, err := q.CreateSession(ctx, db.CreateSessionParams{
			ID:        uuid.Must(uuid.NewV7()),
			UserID:    user.ID,
			TokenHash: uuid.Must(uuid.NewV7()).String(),
			UserAgent: "",
			ExpiresAt: time.Now().Add(time.Hour),
		}); err != nil {
			t.Fatalf("create session: %v", err)
		}
	}

	// The e-mail is normalized, so casing and spaces do not matter.
	revoked, err := ResetPasswordByEmail(ctx, pool, "  Ana@Example.com ", "senha-nova-123")
	if err != nil {
		t.Fatalf("ResetPasswordByEmail: %v", err)
	}
	if revoked != 2 {
		t.Fatalf("revoked = %d sessions, want 2", revoked)
	}

	updated, err := q.GetUserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("reload user: %v", err)
	}

	if ok, err := VerifyPassword(updated.PasswordHash, "senha-nova-123"); err != nil || !ok {
		t.Fatalf("new password does not verify (err=%v)", err)
	}
	if ok, _ := VerifyPassword(updated.PasswordHash, "senha-antiga-123"); ok {
		t.Fatal("old password still verifies")
	}
}

func TestResetPasswordByEmailRejectsUnknownUser(t *testing.T) {
	pool := testutil.Pool(t)

	_, err := ResetPasswordByEmail(context.Background(), pool, "ninguem@example.com", "senha-nova-123")
	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("ResetPasswordByEmail = %v, want ErrUserNotFound", err)
	}
}

func TestResetPasswordByEmailValidatesBeforeTouchingTheDatabase(t *testing.T) {
	// A nil pool proves the checks run before any query.
	if _, err := ResetPasswordByEmail(context.Background(), nil, "ana@example.com", "curta"); err == nil {
		t.Fatal("weak password was accepted")
	}
	if _, err := ResetPasswordByEmail(context.Background(), nil, "not-an-email", "senha-nova-123"); err == nil {
		t.Fatal("invalid e-mail was accepted")
	}
}
