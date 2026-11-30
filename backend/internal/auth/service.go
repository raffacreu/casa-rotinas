// Package auth owns credentials, sessions and invitations.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kraven_pedra/casa-rotinas/internal/db"
	"github.com/kraven_pedra/casa-rotinas/internal/httpx"
	"github.com/kraven_pedra/casa-rotinas/internal/identity"
)

const (
	// SessionTTL is how long a session cookie lasts without use.
	SessionTTL = 30 * 24 * time.Hour
	touchEvery = time.Hour
	// DefaultTimezone is used when a household is created.
	DefaultTimezone = "America/Sao_Paulo"
	// setupLockKey serialises the one-time setup across instances.
	setupLockKey = int64(9135701)
)

var (
	// ErrSetupDone means the instance already has a household.
	ErrSetupDone = errors.New("setup already completed")
	// ErrInvalidCredentials is returned for any failed login, without detail.
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrUnauthenticated means the session is missing or expired.
	ErrUnauthenticated = errors.New("unauthenticated")
	// ErrInvalidInvite means the token is unknown, used or expired.
	ErrInvalidInvite = errors.New("invalid or expired invitation")
	// ErrEmailTaken means the email already belongs to an account.
	ErrEmailTaken = errors.New("email already registered")
)

// Service implements the authentication use cases.
type Service struct {
	pool      *pgxpool.Pool
	baseURL   string
	inviteTTL time.Duration
	now       func() time.Time
}

// NewService wires a Service. baseURL is used to build invitation links.
func NewService(pool *pgxpool.Pool, baseURL string, inviteTTL time.Duration) *Service {
	return &Service{pool: pool, baseURL: strings.TrimRight(baseURL, "/"), inviteTTL: inviteTTL, now: time.Now}
}

// Result is a freshly created session plus the caller identity.
type Result struct {
	Token     string
	ExpiresAt time.Time
	Identity  identity.Identity
}

// SetupInput is the first-run payload.
type SetupInput struct {
	HouseholdName string `json:"household_name"`
	DisplayName   string `json:"display_name"`
	Email         string `json:"email"`
	Password      string `json:"password"`
}

// LoginInput is the login payload.
type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// InviteResult carries the one-time invitation link.
type InviteResult struct {
	URL       string
	Email     string
	ExpiresAt time.Time
}

// Preview is the public view of an invitation.
type Preview struct {
	HouseholdName string
	Email         string
	InvitedByName string
	ExpiresAt     time.Time
}

// AcceptInput is the invitation acceptance payload.
type AcceptInput struct {
	Token       string
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
}

// Setup creates the household and its owner. It fails if any user exists.
func (s *Service) Setup(ctx context.Context, in SetupInput, userAgent string) (Result, error) {
	if err := in.validate(); err != nil {
		return Result{}, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("begin setup tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", setupLockKey); err != nil {
		return Result{}, fmt.Errorf("acquire setup lock: %w", err)
	}

	q := db.New(tx)

	count, err := q.CountUsers(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("count users: %w", err)
	}
	if count > 0 {
		return Result{}, ErrSetupDone
	}

	hash, err := HashPassword(in.Password)
	if err != nil {
		return Result{}, fmt.Errorf("hash password: %w", err)
	}

	householdID, err := uuid.NewV7()
	if err != nil {
		return Result{}, fmt.Errorf("new household id: %w", err)
	}
	userID, err := uuid.NewV7()
	if err != nil {
		return Result{}, fmt.Errorf("new user id: %w", err)
	}

	if _, err := q.CreateHousehold(ctx, db.CreateHouseholdParams{
		ID:       householdID,
		Name:     in.HouseholdName,
		Timezone: DefaultTimezone,
	}); err != nil {
		return Result{}, fmt.Errorf("create household: %w", err)
	}

	if _, err := q.CreateUser(ctx, db.CreateUserParams{
		ID:           userID,
		Email:        in.Email,
		PasswordHash: hash,
		DisplayName:  in.DisplayName,
	}); err != nil {
		return Result{}, fmt.Errorf("create user: %w", err)
	}

	if err := q.AddMember(ctx, db.AddMemberParams{
		HouseholdID: householdID,
		UserID:      userID,
		Role:        "owner",
	}); err != nil {
		return Result{}, fmt.Errorf("add owner: %w", err)
	}

	token, expires, sessionID, err := s.createSession(ctx, q, userID, userAgent)
	if err != nil {
		return Result{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("commit setup: %w", err)
	}

	return Result{
		Token:     token,
		ExpiresAt: expires,
		Identity: identity.Identity{
			UserID:        userID,
			SessionID:     sessionID,
			HouseholdID:   householdID,
			Role:          "owner",
			Email:         in.Email,
			DisplayName:   in.DisplayName,
			HouseholdName: in.HouseholdName,
			Timezone:      DefaultTimezone,
		},
	}, nil
}

// Login verifies credentials and opens a session.
func (s *Service) Login(ctx context.Context, in LoginInput, userAgent string) (Result, error) {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if in.Email == "" || in.Password == "" {
		return Result{}, httpx.NewBadRequest("informe e-mail e senha", nil)
	}

	q := db.New(s.pool)

	user, err := q.GetUserByEmail(ctx, in.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		_, _ = VerifyPassword(dummyHash, in.Password)
		return Result{}, ErrInvalidCredentials
	}
	if err != nil {
		return Result{}, fmt.Errorf("lookup user: %w", err)
	}

	ok, err := VerifyPassword(user.PasswordHash, in.Password)
	if err != nil || !ok {
		return Result{}, ErrInvalidCredentials
	}

	member, err := q.GetMembership(ctx, user.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{}, ErrInvalidCredentials
	}
	if err != nil {
		return Result{}, fmt.Errorf("lookup membership: %w", err)
	}

	token, expires, sessionID, err := s.createSession(ctx, q, user.ID, userAgent)
	if err != nil {
		return Result{}, err
	}

	return Result{
		Token:     token,
		ExpiresAt: expires,
		Identity: identity.Identity{
			UserID:        user.ID,
			SessionID:     sessionID,
			HouseholdID:   member.HouseholdID,
			Role:          member.Role,
			Email:         user.Email,
			DisplayName:   user.DisplayName,
			HouseholdName: member.HouseholdName,
			Timezone:      member.HouseholdTimezone,
		},
	}, nil
}

// Logout revokes a session.
func (s *Service) Logout(ctx context.Context, sessionID uuid.UUID) error {
	if err := db.New(s.pool).DeleteSession(ctx, sessionID); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// Authenticate resolves a raw cookie token to an identity.
func (s *Service) Authenticate(ctx context.Context, token string) (identity.Identity, error) {
	if token == "" {
		return identity.Identity{}, ErrUnauthenticated
	}

	q := db.New(s.pool)
	row, err := q.GetSessionByTokenHash(ctx, hashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.Identity{}, ErrUnauthenticated
	}
	if err != nil {
		return identity.Identity{}, fmt.Errorf("lookup session: %w", err)
	}

	if s.now().Sub(row.LastSeenAt) > touchEvery {
		// Best effort: a failed touch only costs an extra write later.
		_ = q.TouchSession(ctx, row.ID)
	}

	return identity.Identity{
		UserID:        row.UserID,
		SessionID:     row.ID,
		HouseholdID:   row.HouseholdID,
		Role:          row.Role,
		Email:         row.Email,
		DisplayName:   row.DisplayName,
		HouseholdName: row.HouseholdName,
		Timezone:      row.HouseholdTimezone,
	}, nil
}

// HasUsers reports whether the instance has been set up already.
func (s *Service) HasUsers(ctx context.Context) (bool, error) {
	n, err := db.New(s.pool).CountUsers(ctx)
	if err != nil {
		return false, fmt.Errorf("count users: %w", err)
	}
	return n > 0, nil
}

// CreateInvite issues a single-use invitation link for the actor's household.
func (s *Service) CreateInvite(ctx context.Context, actor identity.Identity, email string) (InviteResult, error) {
	normalized, ok := normalizeEmail(email)
	if !ok {
		return InviteResult{}, httpx.NewFieldError("email", "e-mail inválido")
	}

	q := db.New(s.pool)

	if _, err := q.GetUserByEmail(ctx, normalized); err == nil {
		return InviteResult{}, ErrEmailTaken
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return InviteResult{}, fmt.Errorf("check existing user: %w", err)
	}

	token, err := randomToken()
	if err != nil {
		return InviteResult{}, err
	}

	id, err := uuid.NewV7()
	if err != nil {
		return InviteResult{}, fmt.Errorf("new invitation id: %w", err)
	}

	expires := s.now().Add(s.inviteTTL)
	if _, err := q.CreateInvitation(ctx, db.CreateInvitationParams{
		ID:          id,
		HouseholdID: actor.HouseholdID,
		Email:       normalized,
		TokenHash:   hashToken(token),
		InvitedBy:   actor.UserID,
		ExpiresAt:   expires,
	}); err != nil {
		return InviteResult{}, fmt.Errorf("create invitation: %w", err)
	}

	return InviteResult{
		URL:       s.baseURL + "/invite/" + token,
		Email:     normalized,
		ExpiresAt: expires,
	}, nil
}

// PreviewInvite resolves an invitation token for the public invite page.
func (s *Service) PreviewInvite(ctx context.Context, token string) (Preview, error) {
	if token == "" {
		return Preview{}, ErrInvalidInvite
	}

	row, err := db.New(s.pool).GetInvitationByTokenHash(ctx, hashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return Preview{}, ErrInvalidInvite
	}
	if err != nil {
		return Preview{}, fmt.Errorf("lookup invitation: %w", err)
	}

	return Preview{
		HouseholdName: row.HouseholdName,
		Email:         row.Email,
		InvitedByName: row.InvitedByName,
		ExpiresAt:     row.ExpiresAt,
	}, nil
}

// AcceptInvite creates the invited user and opens a session.
func (s *Service) AcceptInvite(ctx context.Context, in AcceptInput, userAgent string) (Result, error) {
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if err := validateProfile(in.DisplayName, in.Password); err != nil {
		return Result{}, err
	}
	if in.Token == "" {
		return Result{}, ErrInvalidInvite
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("begin accept tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := db.New(tx)

	inv, err := q.GetInvitationByTokenHash(ctx, hashToken(in.Token))
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{}, ErrInvalidInvite
	}
	if err != nil {
		return Result{}, fmt.Errorf("lookup invitation: %w", err)
	}

	if _, err := q.GetUserByEmail(ctx, inv.Email); err == nil {
		return Result{}, ErrEmailTaken
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return Result{}, fmt.Errorf("check existing user: %w", err)
	}

	hash, err := HashPassword(in.Password)
	if err != nil {
		return Result{}, fmt.Errorf("hash password: %w", err)
	}

	userID, err := uuid.NewV7()
	if err != nil {
		return Result{}, fmt.Errorf("new user id: %w", err)
	}

	if _, err := q.CreateUser(ctx, db.CreateUserParams{
		ID:           userID,
		Email:        inv.Email,
		PasswordHash: hash,
		DisplayName:  in.DisplayName,
	}); err != nil {
		return Result{}, fmt.Errorf("create user: %w", err)
	}

	if err := q.AddMember(ctx, db.AddMemberParams{
		HouseholdID: inv.HouseholdID,
		UserID:      userID,
		Role:        "member",
	}); err != nil {
		return Result{}, fmt.Errorf("add member: %w", err)
	}

	if err := q.AcceptInvitation(ctx, inv.ID); err != nil {
		return Result{}, fmt.Errorf("mark invitation accepted: %w", err)
	}

	token, expires, sessionID, err := s.createSession(ctx, q, userID, userAgent)
	if err != nil {
		return Result{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("commit accept: %w", err)
	}

	return Result{
		Token:     token,
		ExpiresAt: expires,
		Identity: identity.Identity{
			UserID:        userID,
			SessionID:     sessionID,
			HouseholdID:   inv.HouseholdID,
			Role:          "member",
			Email:         inv.Email,
			DisplayName:   in.DisplayName,
			HouseholdName: inv.HouseholdName,
			Timezone:      inv.HouseholdTimezone,
		},
	}, nil
}

func (s *Service) createSession(ctx context.Context, q *db.Queries, userID uuid.UUID, userAgent string) (string, time.Time, uuid.UUID, error) {
	token, err := randomToken()
	if err != nil {
		return "", time.Time{}, uuid.Nil, err
	}

	id, err := uuid.NewV7()
	if err != nil {
		return "", time.Time{}, uuid.Nil, fmt.Errorf("new session id: %w", err)
	}

	expires := s.now().Add(SessionTTL)
	if _, err := q.CreateSession(ctx, db.CreateSessionParams{
		ID:        id,
		UserID:    userID,
		TokenHash: hashToken(token),
		UserAgent: truncate(userAgent, 300),
		ExpiresAt: expires,
	}); err != nil {
		return "", time.Time{}, uuid.Nil, fmt.Errorf("create session: %w", err)
	}

	return token, expires, id, nil
}

func (in *SetupInput) validate() error {
	in.HouseholdName = strings.TrimSpace(in.HouseholdName)
	in.DisplayName = strings.TrimSpace(in.DisplayName)

	v := httpx.Validate{}
	v.Add("household_name", "informe o nome da casa", in.HouseholdName == "")
	v.Add("household_name", "máximo de 80 caracteres", runeLen(in.HouseholdName) > 80)
	if err := validateProfile(in.DisplayName, in.Password); err != nil {
		if bad, ok := err.(*httpx.BadRequest); ok {
			for field, msg := range bad.Fields {
				v[field] = msg
			}
		}
	}
	if normalized, ok := normalizeEmail(in.Email); ok {
		in.Email = normalized
	} else {
		v["email"] = "e-mail inválido"
	}
	return v.Err()
}

func validateProfile(displayName, password string) error {
	v := httpx.Validate{}
	v.Add("display_name", "informe seu nome", displayName == "")
	v.Add("display_name", "máximo de 80 caracteres", runeLen(displayName) > 80)
	v.Add("password", "mínimo de 8 caracteres", len(password) < 8)
	v.Add("password", "máximo de 128 caracteres", len(password) > 128)
	return v.Err()
}

func normalizeEmail(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, " \t\n") {
		return "", false
	}
	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Name != "" || addr.Address != trimmed {
		return "", false
	}
	normalized := strings.ToLower(addr.Address)
	if len(normalized) > 254 || !strings.Contains(normalized, "@") {
		return "", false
	}
	return normalized, true
}

func randomToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

func runeLen(s string) int { return len([]rune(s)) }
