// Package occurrences materializes task occurrences and serves the occurrence
// endpoints.
package occurrences

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kraven_pedra/casa-rotinas/internal/db"
	"github.com/kraven_pedra/casa-rotinas/internal/tasks"
)

const (
	// WindowDaysBack lets a server that was off for a week backfill on boot
	// instead of inventing a separate catch-up path.
	WindowDaysBack = 7
	// WindowDaysForward is how far ahead occurrences exist as rows.
	WindowDaysForward = 56
	// MaxBackfillPerTask caps the first generation of a task whose dtstart is
	// far in the past. See docs/decisions/0003-occurrence-backfill.md.
	MaxBackfillPerTask = 366
)

// ErrTaskNotFound is returned by SyncTask when the task does not belong to the
// household or no longer exists.
var ErrTaskNotFound = errors.New("task not found")

// Generator materializes task occurrences. It is idempotent and safe to run
// concurrently with itself.
type Generator struct {
	pool *pgxpool.Pool
	q    *db.Queries
	log  *slog.Logger
	now  func() time.Time
}

// NewGenerator wires the job. now may be nil; tests pass a fixed clock.
func NewGenerator(pool *pgxpool.Pool, log *slog.Logger, now func() time.Time) *Generator {
	if now == nil {
		now = time.Now
	}
	return &Generator{pool: pool, q: db.New(pool), log: log, now: now}
}

// Run materializes occurrences for every household. Households are independent:
// one failure is logged and the rest still run.
func (g *Generator) Run(ctx context.Context) error {
	households, err := g.q.ListHouseholds(ctx)
	if err != nil {
		return fmt.Errorf("list households: %w", err)
	}

	var errs []error
	for _, hh := range households {
		if err := g.runHousehold(ctx, hh); err != nil {
			errs = append(errs, fmt.Errorf("household %s: %w", hh.ID, err))
		}
	}
	return errors.Join(errs...)
}

// SyncTask regenerates a single task after it was created or edited: future
// pending occurrences are dropped, then the rule is expanded again. Past and
// handled occurrences are never touched (SPEC.md §5.1).
func (g *Generator) SyncTask(ctx context.Context, householdID, taskID uuid.UUID) error {
	return pgx.BeginFunc(ctx, g.pool, func(tx pgx.Tx) error {
		if err := lockHousehold(ctx, tx, householdID); err != nil {
			return err
		}
		qtx := g.q.WithTx(tx)

		hh, err := qtx.GetHousehold(ctx, householdID)
		if err != nil {
			return fmt.Errorf("get household: %w", err)
		}
		loc := g.location(hh)
		today := todayIn(loc, g.now())

		if _, err := qtx.DeleteFuturePendingOccurrences(ctx, db.DeleteFuturePendingOccurrencesParams{
			HouseholdID: householdID,
			TaskID:      taskID,
			FromDueOn:   today,
		}); err != nil {
			return fmt.Errorf("delete future pending occurrences: %w", err)
		}

		t, err := qtx.GetTaskForGeneration(ctx, db.GetTaskForGenerationParams{
			ID:          taskID,
			HouseholdID: householdID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrTaskNotFound
		}
		if err != nil {
			return fmt.Errorf("get task: %w", err)
		}
		if !t.Active {
			return nil
		}

		return g.generate(ctx, qtx, t.HouseholdID, t.ID, t.Rrule, t.Dtstart, today, loc)
	})
}

func (g *Generator) runHousehold(ctx context.Context, hh db.Household) error {
	loc := g.location(hh)
	today := todayIn(loc, g.now())

	return pgx.BeginFunc(ctx, g.pool, func(tx pgx.Tx) error {
		// Serializes this household against concurrent job runs and against
		// SyncTask, so delete-then-regenerate never interleaves with an insert.
		if err := lockHousehold(ctx, tx, hh.ID); err != nil {
			return err
		}
		qtx := g.q.WithTx(tx)

		active, err := qtx.ListActiveTasksForHousehold(ctx, hh.ID)
		if err != nil {
			return fmt.Errorf("list active tasks: %w", err)
		}

		for _, t := range active {
			if err := g.generate(ctx, qtx, t.HouseholdID, t.ID, t.Rrule, t.Dtstart, today, loc); err != nil {
				return err
			}
		}
		return nil
	})
}

func (g *Generator) generate(
	ctx context.Context,
	qtx *db.Queries,
	householdID, taskID uuid.UUID,
	rruleBody *string,
	dtstart, today time.Time,
	loc *time.Location,
) error {
	first, err := isFirstGeneration(ctx, qtx, taskID)
	if err != nil {
		return err
	}

	dates, err := occurrenceDates(rruleBody, dtstart, today, loc, first)
	if err != nil {
		return fmt.Errorf("task %s: %w", taskID, err)
	}

	for _, due := range dates {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("new occurrence id: %w", err)
		}
		if _, err := qtx.InsertOccurrence(ctx, db.InsertOccurrenceParams{
			ID:          id,
			HouseholdID: householdID,
			TaskID:      taskID,
			DueOn:       due,
		}); err != nil {
			return fmt.Errorf("insert occurrence %s: %w", due.Format(time.DateOnly), err)
		}
	}
	return nil
}

// occurrenceDates returns the dates a task should exist on. A task without an
// rrule is a one-off and keeps exactly one occurrence at its dtstart.
func occurrenceDates(
	rruleBody *string,
	dtstart, today time.Time,
	loc *time.Location,
	first bool,
) ([]time.Time, error) {
	start := tasks.DateOnly(dtstart, loc)
	if rruleBody == nil || strings.TrimSpace(*rruleBody) == "" {
		return []time.Time{start}, nil
	}

	rule, err := tasks.Parse(*rruleBody, dtstart, loc)
	if err != nil {
		return nil, err
	}

	from := today.AddDate(0, 0, -WindowDaysBack)
	if first && start.Before(from) {
		from = start
	}

	dates := tasks.Expand(rule, from, today.AddDate(0, 0, WindowDaysForward), loc)
	if len(dates) > MaxBackfillPerTask {
		dates = dates[len(dates)-MaxBackfillPerTask:]
	}
	return dates, nil
}

// isFirstGeneration reports whether the task has no occurrences yet, which is
// when a dtstart in the past is backfilled.
func isFirstGeneration(ctx context.Context, qtx *db.Queries, taskID uuid.UUID) (bool, error) {
	n, err := qtx.CountOccurrencesByTask(ctx, taskID)
	if err != nil {
		return false, fmt.Errorf("count occurrences: %w", err)
	}
	return n == 0, nil
}

func (g *Generator) location(hh db.Household) *time.Location {
	loc, err := time.LoadLocation(hh.Timezone)
	if err != nil {
		g.log.Warn("invalid household timezone; using UTC",
			slog.String("household_id", hh.ID.String()),
			slog.String("timezone", hh.Timezone),
		)
		return time.UTC
	}
	return loc
}

func todayIn(loc *time.Location, now time.Time) time.Time {
	t := now.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
}

func lockHousehold(ctx context.Context, tx pgx.Tx, householdID uuid.UUID) error {
	if _, err := tx.Exec(ctx,
		"SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", householdID.String(),
	); err != nil {
		return fmt.Errorf("lock household: %w", err)
	}
	return nil
}
