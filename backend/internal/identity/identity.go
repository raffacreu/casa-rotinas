// Package identity carries the authenticated caller through the request
// context. It is the only place household scope comes from (AGENTS.md R1).
package identity

import (
	"context"

	"github.com/google/uuid"
)

// Identity is the authenticated member acting on a request.
type Identity struct {
	UserID        uuid.UUID
	SessionID     uuid.UUID
	HouseholdID   uuid.UUID
	Role          string
	Email         string
	DisplayName   string
	HouseholdName string
	Timezone      string
}

// IsOwner reports whether the member owns the household.
func (i Identity) IsOwner() bool { return i.Role == "owner" }

type ctxKey struct{}

// NewContext attaches the identity to ctx.
func NewContext(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// FromContext returns the identity, if the request was authenticated.
func FromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(ctxKey{}).(Identity)
	return id, ok
}

// MustFromContext is for handlers already behind Require; it panics otherwise,
// which the recover middleware turns into a 500.
func MustFromContext(ctx context.Context) Identity {
	id, ok := FromContext(ctx)
	if !ok {
		panic("identity missing: handler is not behind auth.Require")
	}
	return id
}
