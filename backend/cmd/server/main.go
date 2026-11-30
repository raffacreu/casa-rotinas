package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kraven_pedra/casa-rotinas/internal/config"
	"github.com/kraven_pedra/casa-rotinas/internal/database"
	"github.com/kraven_pedra/casa-rotinas/internal/db"
	"github.com/kraven_pedra/casa-rotinas/internal/occurrences"
	"github.com/kraven_pedra/casa-rotinas/internal/server"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.SlogLevel()}))
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := database.Migrate(cfg.DatabaseURL, log); err != nil {
		return err
	}

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	go purgeExpiredSessions(ctx, pool, log)

	// Occurrences must exist before the first request, so a fresh boot shows the
	// right Today screen; the ticker keeps them materialized afterwards.
	generator := occurrences.NewGenerator(pool, log, nil)
	bootCtx, cancelBoot := context.WithTimeout(ctx, 30*time.Second)
	if err := generator.Run(bootCtx); err != nil {
		log.Warn("initial occurrence generation failed", slog.String("error", err.Error()))
	}
	cancelBoot()
	go runOccurrenceJob(ctx, generator, log)

	handler := server.New(server.Deps{
		Pool:          pool,
		Log:           log,
		BaseURL:       cfg.BaseURL,
		InviteTTL:     cfg.InviteTTL,
		SecureCookies: cfg.SecureCookies(),
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening",
			slog.String("addr", srv.Addr),
			slog.String("base_url", cfg.BaseURL),
			slog.String("env", cfg.Env),
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	log.Info("stopped")
	return nil
}

func runOccurrenceJob(ctx context.Context, generator *occurrences.Generator, log *slog.Logger) {
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := generator.Run(ctx); err != nil {
				log.Warn("occurrence generation failed", slog.String("error", err.Error()))
			}
		}
	}
}

func purgeExpiredSessions(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) {
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()

	queries := db.New(pool)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n, err := queries.DeleteExpiredSessions(ctx)
			if err != nil {
				log.Warn("purge sessions failed", slog.String("error", err.Error()))
				continue
			}
			if n > 0 {
				log.Info("purged expired sessions", slog.Int64("count", n))
			}
		}
	}
}
