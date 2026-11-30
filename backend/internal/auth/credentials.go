package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kraven_pedra/casa-rotinas/internal/db"
	"github.com/kraven_pedra/casa-rotinas/internal/httpx"
	"github.com/kraven_pedra/casa-rotinas/internal/identity"
)

var (
	// ErrForbidden means the caller may not perform this action.
	ErrForbidden = errors.New("forbidden")
	// ErrMemberNotFound means the target is not a member of the caller's household.
	ErrMemberNotFound = errors.New("member not found")
	// ErrUserNotFound means no account uses that e-mail.
	ErrUserNotFound = errors.New("user not found")
)

// temporaryPasswordAlphabet drops characters that are easy to confuse when the
// password is read out loud or copied by hand (0/O, 1/l/I).
const temporaryPasswordAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

// ChangePasswordInput is the self-service password change payload.
type ChangePasswordInput struct {
	CurrentPassword string
	NewPassword     string
}

// ResetResult carries the one-time password generated for another member.
type ResetResult struct {
	Email    string
	Password string
}

// PasswordProblem returns the policy violation for a password, or "" when it is
// acceptable. The same rule guards setup, invitations, changes and the CLI.
func PasswordProblem(password string) string {
	switch {
	case len(password) < 8:
		return "mínimo de 8 caracteres"
	case len(password) > 128:
		return "máximo de 128 caracteres"
	}
	return ""
}

// ChangePassword replaces the caller's password and revokes every other session
// of that user. The session making the request stays valid.
func (s *Service) ChangePassword(ctx context.Context, actor identity.Identity, in ChangePasswordInput) error {
	v := httpx.Validate{}
	v.Add("current_password", "informe a senha atual", in.CurrentPassword == "")
	if problem := PasswordProblem(in.NewPassword); problem != "" {
		v.Add("new_password", problem, true)
	}
	if err := v.Err(); err != nil {
		return err
	}

	q := db.New(s.pool)
	user, err := q.GetUserByID(ctx, actor.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrUnauthenticated
	}
	if err != nil {
		return fmt.Errorf("load user: %w", err)
	}

	ok, err := VerifyPassword(user.PasswordHash, in.CurrentPassword)
	if err != nil {
		return fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		return httpx.NewFieldError("current_password", "senha atual incorreta")
	}

	hash, err := HashPassword(in.NewPassword)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		qtx := q.WithTx(tx)

		if err := qtx.UpdateUserPassword(ctx, db.UpdateUserPasswordParams{
			ID:           actor.UserID,
			PasswordHash: hash,
		}); err != nil {
			return fmt.Errorf("update password: %w", err)
		}

		keep := actor.SessionID
		if _, err := qtx.DeleteSessionsByUser(ctx, db.DeleteSessionsByUserParams{
			UserID:        actor.UserID,
			KeepSessionID: &keep,
		}); err != nil {
			return fmt.Errorf("revoke other sessions: %w", err)
		}
		return nil
	})
}

// ResetPassword generates a temporary password for another member of the same
// household. Only the owner may do it, and the generated password is returned
// exactly once (AGENTS.md R2).
func (s *Service) ResetPassword(
	ctx context.Context,
	actor identity.Identity,
	targetID uuid.UUID,
) (ResetResult, error) {
	if !actor.IsOwner() {
		return ResetResult{}, ErrForbidden
	}
	if targetID == actor.UserID {
		return ResetResult{}, httpx.NewFieldError("id", "use a troca de senha para a própria conta")
	}

	q := db.New(s.pool)

	member, err := q.IsHouseholdMember(ctx, db.IsHouseholdMemberParams{
		HouseholdID: actor.HouseholdID,
		UserID:      targetID,
	})
	if err != nil {
		return ResetResult{}, fmt.Errorf("check membership: %w", err)
	}
	if !member {
		return ResetResult{}, ErrMemberNotFound
	}

	target, err := q.GetUserByID(ctx, targetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ResetResult{}, ErrMemberNotFound
	}
	if err != nil {
		return ResetResult{}, fmt.Errorf("load target user: %w", err)
	}

	password, err := temporaryPassword()
	if err != nil {
		return ResetResult{}, err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return ResetResult{}, fmt.Errorf("hash password: %w", err)
	}

	if err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		qtx := q.WithTx(tx)

		if err := qtx.UpdateUserPassword(ctx, db.UpdateUserPasswordParams{
			ID:           target.ID,
			PasswordHash: hash,
		}); err != nil {
			return fmt.Errorf("update password: %w", err)
		}
		if _, err := qtx.DeleteSessionsByUser(ctx, db.DeleteSessionsByUserParams{
			UserID: target.ID,
		}); err != nil {
			return fmt.Errorf("revoke sessions: %w", err)
		}
		return nil
	}); err != nil {
		return ResetResult{}, err
	}

	return ResetResult{Email: target.Email, Password: password}, nil
}

// ResetPasswordByEmail is the CLI escape hatch for the locked-out case: it
// rewrites the password of an account and revokes its sessions, returning how
// many were dropped. It needs only a database connection (ADR 0004).
func ResetPasswordByEmail(
	ctx context.Context,
	pool *pgxpool.Pool,
	email, password string,
) (int64, error) {
	normalized, ok := normalizeEmail(email)
	if !ok {
		return 0, fmt.Errorf("e-mail inválido: %q", email)
	}
	if problem := PasswordProblem(password); problem != "" {
		return 0, fmt.Errorf("senha inválida: %s", problem)
	}

	q := db.New(pool)
	user, err := q.GetUserByEmail(ctx, normalized)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("%w: %s", ErrUserNotFound, normalized)
	}
	if err != nil {
		return 0, fmt.Errorf("load user: %w", err)
	}

	hash, err := HashPassword(password)
	if err != nil {
		return 0, fmt.Errorf("hash password: %w", err)
	}

	var revoked int64
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		qtx := q.WithTx(tx)

		if err := qtx.UpdateUserPassword(ctx, db.UpdateUserPasswordParams{
			ID:           user.ID,
			PasswordHash: hash,
		}); err != nil {
			return fmt.Errorf("update password: %w", err)
		}
		n, err := qtx.DeleteSessionsByUser(ctx, db.DeleteSessionsByUserParams{UserID: user.ID})
		if err != nil {
			return fmt.Errorf("revoke sessions: %w", err)
		}
		revoked = n
		return nil
	})
	return revoked, err
}

// temporaryPassword returns a 12-character password in three groups, readable
// over the phone ("k7m2-q9vx-3ftr").
func temporaryPassword() (string, error) {
	const groups, groupLen = 3, 4
	raw := make([]byte, groups*groupLen)

	limit := big.NewInt(int64(len(temporaryPasswordAlphabet)))
	for i := range raw {
		n, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", fmt.Errorf("generate password: %w", err)
		}
		raw[i] = temporaryPasswordAlphabet[n.Int64()]
	}

	return fmt.Sprintf("%s-%s-%s", raw[0:4], raw[4:8], raw[8:12]), nil
}
