// Package household exposes the household and its members.
package household

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/kraven_pedra/casa-rotinas/internal/db"
	"github.com/kraven_pedra/casa-rotinas/internal/httpx"
	"github.com/kraven_pedra/casa-rotinas/internal/identity"
)

// Handler serves the household endpoints.
type Handler struct {
	q   *db.Queries
	log *slog.Logger
}

// NewHandler wires the household HTTP layer.
func NewHandler(q *db.Queries, log *slog.Logger) *Handler {
	return &Handler{q: q, log: log}
}

type householdView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Timezone string `json:"timezone"`
}

type memberView struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
	Role        string `json:"role"`
	JoinedAt    string `json:"joined_at"`
}

// Get returns the household and its members.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	hh, err := h.q.GetHousehold(r.Context(), id.HouseholdID)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	members, err := h.q.ListMembers(r.Context(), id.HouseholdID)
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	out := make([]memberView, 0, len(members))
	for _, m := range members {
		out = append(out, memberView{
			ID:          m.ID.String(),
			DisplayName: m.DisplayName,
			Email:       m.Email,
			Role:        m.Role,
			JoinedAt:    m.JoinedAt.UTC().Format(time.RFC3339),
		})
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"household": householdView{ID: hh.ID.String(), Name: hh.Name, Timezone: hh.Timezone},
		"members":   out,
	})
}

// Update changes the household name and/or timezone.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	var body struct {
		Name     *string `json:"name"`
		Timezone *string `json:"timezone"`
	}
	if err := httpx.BindInto(w, r, &body); err != nil {
		if !httpx.WriteBadRequest(w, r, err) {
			httpx.Internal(w, r, h.log, err)
		}
		return
	}

	v := httpx.Validate{}
	if body.Name != nil {
		trimmed := strings.TrimSpace(*body.Name)
		body.Name = &trimmed
		v.Add("name", "informe o nome da casa", trimmed == "")
		v.Add("name", "máximo de 80 caracteres", len([]rune(trimmed)) > 80)
	}
	if body.Timezone != nil {
		tz := strings.TrimSpace(*body.Timezone)
		body.Timezone = &tz
		if _, err := time.LoadLocation(tz); err != nil {
			v["timezone"] = "fuso horário inválido"
		}
	}
	if err := v.Err(); err != nil {
		_ = httpx.WriteBadRequest(w, r, err)
		return
	}

	hh, err := h.q.UpdateHousehold(r.Context(), db.UpdateHouseholdParams{
		ID:       id.HouseholdID,
		Name:     body.Name,
		Timezone: body.Timezone,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, householdView{
		ID:       hh.ID.String(),
		Name:     hh.Name,
		Timezone: hh.Timezone,
	})
}
