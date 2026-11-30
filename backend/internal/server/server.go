// Package server assembles the HTTP router from its dependencies.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kraven_pedra/casa-rotinas/internal/auth"
	"github.com/kraven_pedra/casa-rotinas/internal/db"
	"github.com/kraven_pedra/casa-rotinas/internal/household"
	"github.com/kraven_pedra/casa-rotinas/internal/httpx"
	"github.com/kraven_pedra/casa-rotinas/internal/inventory"
	"github.com/kraven_pedra/casa-rotinas/internal/occurrences"
	"github.com/kraven_pedra/casa-rotinas/internal/shopping"
	"github.com/kraven_pedra/casa-rotinas/internal/tasks"
	"github.com/kraven_pedra/casa-rotinas/internal/webui"
)

// Deps is everything the router needs, so tests can build one without env vars.
type Deps struct {
	Pool          *pgxpool.Pool
	Log           *slog.Logger
	BaseURL       string
	InviteTTL     time.Duration
	SecureCookies bool
	// Now is the clock used by task and occurrence handlers. Nil means time.Now.
	Now func() time.Time
}

// New returns the fully wired handler, middleware included.
func New(d Deps) http.Handler {
	q := db.New(d.Pool)

	now := d.Now
	if now == nil {
		now = time.Now
	}

	authService := auth.NewService(d.Pool, d.BaseURL, d.InviteTTL)
	authHandler := auth.NewHandler(authService, d.Log, d.SecureCookies)
	householdHandler := household.NewHandler(q, d.Log)
	occurrenceGenerator := occurrences.NewGenerator(d.Pool, d.Log, now)
	taskHandler := tasks.NewHandler(q, occurrenceGenerator, d.Log, now)
	occurrenceHandler := occurrences.NewHandler(q, d.Log, now)
	shoppingHandler := shopping.NewHandler(q, d.Log, now)
	inventoryHandler := inventory.NewHandler(q, d.Pool, d.Log, now)

	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/v1/health", health(d.Pool, d.Log))

	mux.HandleFunc("POST /api/v1/setup", authHandler.Setup)
	mux.HandleFunc("GET /api/v1/setup", authHandler.SetupStatus)
	mux.HandleFunc("POST /api/v1/auth/login", authHandler.Login)
	mux.HandleFunc("POST /api/v1/auth/logout", authHandler.Logout)
	mux.Handle("GET /api/v1/me", authHandler.Require(http.HandlerFunc(authHandler.Me)))
	mux.Handle("POST /api/v1/auth/password", authHandler.Require(http.HandlerFunc(authHandler.ChangePassword)))
	mux.Handle("POST /api/v1/members/{id}/password", authHandler.Require(http.HandlerFunc(authHandler.ResetMemberPassword)))

	mux.Handle("GET /api/v1/household", authHandler.Require(http.HandlerFunc(householdHandler.Get)))
	mux.Handle("PATCH /api/v1/household", authHandler.Require(http.HandlerFunc(householdHandler.Update)))

	mux.Handle("POST /api/v1/invitations", authHandler.Require(http.HandlerFunc(authHandler.CreateInvitation)))
	mux.HandleFunc("GET /api/v1/invitations/{token}", authHandler.PreviewInvitation)
	mux.HandleFunc("POST /api/v1/invitations/{token}/accept", authHandler.AcceptInvitation)

	mux.Handle("GET /api/v1/tasks", authHandler.Require(http.HandlerFunc(taskHandler.List)))
	mux.Handle("POST /api/v1/tasks", authHandler.Require(http.HandlerFunc(taskHandler.Create)))
	mux.Handle("GET /api/v1/tasks/{id}", authHandler.Require(http.HandlerFunc(taskHandler.Get)))
	mux.Handle("PATCH /api/v1/tasks/{id}", authHandler.Require(http.HandlerFunc(taskHandler.Update)))
	mux.Handle("DELETE /api/v1/tasks/{id}", authHandler.Require(http.HandlerFunc(taskHandler.Delete)))

	mux.Handle("GET /api/v1/tasks/{id}/occurrences", authHandler.Require(http.HandlerFunc(occurrenceHandler.ListByTask)))
	mux.Handle("GET /api/v1/occurrences", authHandler.Require(http.HandlerFunc(occurrenceHandler.List)))
	mux.Handle("POST /api/v1/occurrences/{id}/complete", authHandler.Require(http.HandlerFunc(occurrenceHandler.Complete)))
	mux.Handle("POST /api/v1/occurrences/{id}/skip", authHandler.Require(http.HandlerFunc(occurrenceHandler.Skip)))
	mux.Handle("POST /api/v1/occurrences/{id}/reopen", authHandler.Require(http.HandlerFunc(occurrenceHandler.Reopen)))

	mux.Handle("GET /api/v1/shopping-lists", authHandler.Require(http.HandlerFunc(shoppingHandler.List)))
	mux.Handle("POST /api/v1/shopping-lists", authHandler.Require(http.HandlerFunc(shoppingHandler.Create)))
	mux.Handle("GET /api/v1/shopping-lists/{id}", authHandler.Require(http.HandlerFunc(shoppingHandler.Get)))
	mux.Handle("PATCH /api/v1/shopping-lists/{id}", authHandler.Require(http.HandlerFunc(shoppingHandler.Update)))
	mux.Handle("DELETE /api/v1/shopping-lists/{id}", authHandler.Require(http.HandlerFunc(shoppingHandler.Delete)))
	mux.Handle("GET /api/v1/shopping-lists/{id}/items", authHandler.Require(http.HandlerFunc(shoppingHandler.ListItems)))
	mux.Handle("POST /api/v1/shopping-lists/{id}/items", authHandler.Require(http.HandlerFunc(shoppingHandler.CreateItem)))
	mux.Handle("POST /api/v1/shopping-lists/{id}/clear-checked", authHandler.Require(http.HandlerFunc(shoppingHandler.ClearChecked)))

	mux.Handle("PATCH /api/v1/items/{id}", authHandler.Require(http.HandlerFunc(shoppingHandler.UpdateItem)))
	mux.Handle("DELETE /api/v1/items/{id}", authHandler.Require(http.HandlerFunc(shoppingHandler.DeleteItem)))
	mux.Handle("POST /api/v1/items/{id}/check", authHandler.Require(http.HandlerFunc(shoppingHandler.Check)))
	mux.Handle("POST /api/v1/items/{id}/uncheck", authHandler.Require(http.HandlerFunc(shoppingHandler.Uncheck)))

	mux.Handle("GET /api/v1/inventory", authHandler.Require(http.HandlerFunc(inventoryHandler.List)))
	mux.Handle("POST /api/v1/inventory", authHandler.Require(http.HandlerFunc(inventoryHandler.Create)))
	mux.Handle("GET /api/v1/inventory/{id}", authHandler.Require(http.HandlerFunc(inventoryHandler.Get)))
	mux.Handle("PATCH /api/v1/inventory/{id}", authHandler.Require(http.HandlerFunc(inventoryHandler.Update)))
	mux.Handle("DELETE /api/v1/inventory/{id}", authHandler.Require(http.HandlerFunc(inventoryHandler.Delete)))
	mux.Handle("POST /api/v1/inventory/{id}/consume", authHandler.Require(http.HandlerFunc(inventoryHandler.Consume)))
	mux.Handle("POST /api/v1/inventory/{id}/adjust", authHandler.Require(http.HandlerFunc(inventoryHandler.Adjust)))
	mux.Handle("POST /api/v1/inventory/{id}/finish", authHandler.Require(http.HandlerFunc(inventoryHandler.Finish)))
	mux.Handle("GET /api/v1/inventory/{id}/movements", authHandler.Require(http.HandlerFunc(inventoryHandler.Movements)))
	mux.Handle("POST /api/v1/shopping-lists/{id}/checkout", authHandler.Require(http.HandlerFunc(inventoryHandler.Checkout)))

	// Unknown API paths must never fall through to the SPA shell.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteProblem(w, r, http.StatusNotFound, "endpoint desconhecido")
	})

	mux.Handle("/", webui.Handler())

	return httpx.Chain(mux,
		httpx.Recover(d.Log),
		httpx.RequestID,
		httpx.Logger(d.Log),
		httpx.SecurityHeaders,
		httpx.CSRF,
	)
}

func health(pool *pgxpool.Pool, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := pool.Ping(ctx); err != nil {
			log.Error("health check failed", slog.String("error", err.Error()))
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{
				"status": "degraded",
				"db":     "unreachable",
			})
			return
		}

		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "db": "ok"})
	}
}
