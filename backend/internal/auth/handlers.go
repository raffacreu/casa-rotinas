package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/kraven_pedra/casa-rotinas/internal/httpx"
	"github.com/kraven_pedra/casa-rotinas/internal/identity"
)

// CookieName is the session cookie (R8/§9).
const CookieName = "sid"

// Handler translates HTTP requests into Service calls.
type Handler struct {
	svc    *Service
	log    *slog.Logger
	secure bool
}

// NewHandler builds the HTTP layer. secure controls the cookie Secure flag.
func NewHandler(svc *Service, log *slog.Logger, secure bool) *Handler {
	return &Handler{svc: svc, log: log, secure: secure}
}

type userView struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
}

type householdView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Timezone string `json:"timezone"`
}

type sessionView struct {
	User      userView      `json:"user"`
	Household householdView `json:"household"`
	Role      string        `json:"role"`
}

func viewFrom(id identity.Identity) sessionView {
	return sessionView{
		User: userView{
			ID:          id.UserID.String(),
			Email:       id.Email,
			DisplayName: id.DisplayName,
		},
		Household: householdView{
			ID:       id.HouseholdID.String(),
			Name:     id.HouseholdName,
			Timezone: id.Timezone,
		},
		Role: id.Role,
	}
}

// Setup creates the first household and its owner.
func (h *Handler) Setup(w http.ResponseWriter, r *http.Request) {
	in, err := httpx.Bind[SetupInput](w, r)
	if err != nil {
		if !httpx.WriteBadRequest(w, r, err) {
			httpx.Internal(w, r, h.log, err)
		}
		return
	}

	res, err := h.svc.Setup(r.Context(), in, r.UserAgent())
	if err != nil {
		h.fail(w, r, err)
		return
	}

	h.issueCookie(w, res.Token, res.ExpiresAt)
	httpx.WriteJSON(w, http.StatusCreated, viewFrom(res.Identity))
}

// SetupStatus is public: the login screen uses it to send a fresh instance to
// /setup instead of showing an impossible login form.
func (h *Handler) SetupStatus(w http.ResponseWriter, r *http.Request) {
	hasUsers, err := h.svc.HasUsers(r.Context())
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"needs_setup": !hasUsers})
}

// Login opens a session.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	in, err := httpx.Bind[LoginInput](w, r)
	if err != nil {
		if !httpx.WriteBadRequest(w, r, err) {
			httpx.Internal(w, r, h.log, err)
		}
		return
	}

	res, err := h.svc.Login(r.Context(), in, r.UserAgent())
	if err != nil {
		h.fail(w, r, err)
		return
	}

	h.issueCookie(w, res.Token, res.ExpiresAt)
	httpx.WriteJSON(w, http.StatusOK, viewFrom(res.Identity))
}

// Logout revokes the current session and always clears the cookie.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(CookieName); err == nil {
		if id, err := h.svc.Authenticate(r.Context(), c.Value); err == nil {
			if err := h.svc.Logout(r.Context(), id.SessionID); err != nil {
				h.log.Warn("logout failed", slog.String("error", err.Error()))
			}
		}
	}
	h.clearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// ChangePassword replaces the caller's own password.
func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := httpx.BindInto(w, r, &body); err != nil {
		if !httpx.WriteBadRequest(w, r, err) {
			httpx.Internal(w, r, h.log, err)
		}
		return
	}

	err := h.svc.ChangePassword(r.Context(), identity.MustFromContext(r.Context()), ChangePasswordInput{
		CurrentPassword: body.CurrentPassword,
		NewPassword:     body.NewPassword,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ResetMemberPassword generates a temporary password for another member. The
// password is in the response once and never stored or logged (R2).
func (h *Handler) ResetMemberPassword(w http.ResponseWriter, r *http.Request) {
	targetID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.NotFound(w, r)
		return
	}

	res, err := h.svc.ResetPassword(r.Context(), identity.MustFromContext(r.Context()), targetID)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]string{
		"email":    res.Email,
		"password": res.Password,
	})
}

// Me returns the caller's identity.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, viewFrom(identity.MustFromContext(r.Context())))
}

// CreateInvitation issues a one-time invite link for the caller's household.
func (h *Handler) CreateInvitation(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email string `json:"email"`
	}
	if err := httpx.BindInto(w, r, &body); err != nil {
		if !httpx.WriteBadRequest(w, r, err) {
			httpx.Internal(w, r, h.log, err)
		}
		return
	}

	res, err := h.svc.CreateInvite(r.Context(), identity.MustFromContext(r.Context()), body.Email)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"invite_url": res.URL,
		"email":      res.Email,
		"expires_at": res.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

// PreviewInvitation is public: it lets the invite page show who invited whom.
func (h *Handler) PreviewInvitation(w http.ResponseWriter, r *http.Request) {
	p, err := h.svc.PreviewInvite(r.Context(), r.PathValue("token"))
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"household_name":  p.HouseholdName,
		"email":           p.Email,
		"invited_by_name": p.InvitedByName,
		"expires_at":      p.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

// AcceptInvitation creates the invited account and opens a session.
func (h *Handler) AcceptInvitation(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DisplayName string `json:"display_name"`
		Password    string `json:"password"`
	}
	if err := httpx.BindInto(w, r, &body); err != nil {
		if !httpx.WriteBadRequest(w, r, err) {
			httpx.Internal(w, r, h.log, err)
		}
		return
	}

	res, err := h.svc.AcceptInvite(r.Context(), AcceptInput{
		Token:       r.PathValue("token"),
		DisplayName: body.DisplayName,
		Password:    body.Password,
	}, r.UserAgent())
	if err != nil {
		h.fail(w, r, err)
		return
	}

	h.issueCookie(w, res.Token, res.ExpiresAt)
	httpx.WriteJSON(w, http.StatusOK, viewFrom(res.Identity))
}

// Require rejects requests without a valid session (R8/§6).
func (h *Handler) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(CookieName)
		if err != nil {
			httpx.Unauthorized(w, r, "")
			return
		}

		id, err := h.svc.Authenticate(r.Context(), c.Value)
		if err != nil {
			if errors.Is(err, ErrUnauthenticated) {
				h.clearCookie(w)
				httpx.Unauthorized(w, r, "sessão expirada; entre novamente")
				return
			}
			httpx.Internal(w, r, h.log, err)
			return
		}

		next.ServeHTTP(w, r.WithContext(identity.NewContext(r.Context(), id)))
	})
}

func (h *Handler) issueCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   h.secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  expires,
		MaxAge:   int(SessionTTL.Seconds()),
	})
}

func (h *Handler) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   h.secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if httpx.WriteBadRequest(w, r, err) {
		return
	}
	switch {
	case errors.Is(err, ErrSetupDone):
		httpx.Conflict(w, r, "a configuração inicial já foi concluída")
	case errors.Is(err, ErrInvalidCredentials):
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "e-mail ou senha inválidos")
	case errors.Is(err, ErrUnauthenticated):
		httpx.Unauthorized(w, r, "")
	case errors.Is(err, ErrInvalidInvite):
		httpx.WriteProblem(w, r, http.StatusGone, "convite inválido ou expirado")
	case errors.Is(err, ErrEmailTaken):
		httpx.Conflict(w, r, "este e-mail já está cadastrado")
	case errors.Is(err, ErrForbidden):
		httpx.Forbidden(w, r, "só o dono da casa pode redefinir a senha de outra pessoa")
	case errors.Is(err, ErrMemberNotFound):
		httpx.NotFound(w, r)
	default:
		httpx.Internal(w, r, h.log, err)
	}
}
