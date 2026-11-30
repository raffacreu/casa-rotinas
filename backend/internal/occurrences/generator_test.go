package occurrences

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kraven_pedra/casa-rotinas/internal/db"
	"github.com/kraven_pedra/casa-rotinas/internal/testutil"
)

// clock is a Monday in Sao Paulo, which keeps weekday assertions readable.
var clock = time.Date(2026, 11, 30, 15, 0, 0, 0, time.UTC)

func fixedClock() time.Time { return clock }

type fixture struct {
	pool *pgxpool.Pool
	q    *db.Queries
	hh   db.Household
	user db.User
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	pool := testutil.Pool(t)
	q := db.New(pool)
	ctx := context.Background()

	hhID := uuid.Must(uuid.NewV7())
	hh, err := q.CreateHousehold(ctx, db.CreateHouseholdParams{
		ID:       hhID,
		Name:     "Casa Pedra",
		Timezone: "America/Sao_Paulo",
	})
	if err != nil {
		t.Fatalf("create household: %v", err)
	}

	userID := uuid.Must(uuid.NewV7())
	user, err := q.CreateUser(ctx, db.CreateUserParams{
		ID:           userID,
		Email:        "ana@example.com",
		PasswordHash: "not-used-in-this-test",
		DisplayName:  "Ana",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	if err := q.AddMember(ctx, db.AddMemberParams{
		HouseholdID: hh.ID,
		UserID:      user.ID,
		Role:        "owner",
	}); err != nil {
		t.Fatalf("add member: %v", err)
	}

	return fixture{pool: pool, q: q, hh: hh, user: user}
}

func (f fixture) createTask(t *testing.T, title string, rrule *string, dtstart time.Time) db.Task {
	t.Helper()
	task, err := f.q.CreateTask(context.Background(), db.CreateTaskParams{
		ID:          uuid.Must(uuid.NewV7()),
		HouseholdID: f.hh.ID,
		Title:       title,
		Notes:       "",
		Category:    "chore",
		Rrule:       rrule,
		Dtstart:     dtstart,
		DueTime:     pgtype.Time{},
		CreatedBy:   f.user.ID,
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	return task
}

func (f fixture) occurrences(t *testing.T, taskID uuid.UUID) []db.ListOccurrencesByTaskRow {
	t.Helper()
	rows, err := f.q.ListOccurrencesByTask(context.Background(), db.ListOccurrencesByTaskParams{
		HouseholdID: f.hh.ID,
		TaskID:      taskID,
		FromDueOn:   time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC),
		ToDueOn:     time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("list occurrences: %v", err)
	}
	return rows
}

func (f fixture) generator() *Generator {
	return NewGenerator(f.pool, slog.New(slog.NewTextHandler(io.Discard, nil)), fixedClock)
}

func dateIn(loc *time.Location, value string) time.Time {
	d, err := time.ParseInLocation(time.DateOnly, value, loc)
	if err != nil {
		panic(err)
	}
	return d
}

func saoPaulo(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	return loc
}

func TestRunMaterializesWeeklyChoreOnce(t *testing.T) {
	f := newFixture(t)
	loc := saoPaulo(t)
	rule := "FREQ=WEEKLY;BYDAY=MO"
	task := f.createTask(t, "Limpeza semanal", &rule, dateIn(loc, "2026-11-30"))

	g := f.generator()
	ctx := context.Background()
	if err := g.Run(ctx); err != nil {
		t.Fatalf("first run: %v", err)
	}
	first := f.occurrences(t, task.ID)

	if err := g.Run(ctx); err != nil {
		t.Fatalf("second run: %v", err)
	}
	second := f.occurrences(t, task.ID)

	if len(first) == 0 {
		t.Fatal("first run materialized nothing")
	}
	if len(second) != len(first) {
		t.Fatalf("second run changed the count: %d -> %d", len(first), len(second))
	}

	seen := make(map[string]bool, len(second))
	for _, occ := range second {
		key := occ.DueOn.Format(time.DateOnly)
		if seen[key] {
			t.Fatalf("duplicated occurrence on %s", key)
		}
		seen[key] = true
		if occ.DueOn.Weekday() != time.Monday {
			t.Errorf("occurrence %s is not a Monday", key)
		}
	}

	// 2026-11-30 .. 2027-01-25 (today + 56 days) has exactly nine Mondays.
	if len(second) != 9 {
		t.Fatalf("got %d occurrences, want 9: %v", len(second), seen)
	}
}

func TestRunIsSafeToRunConcurrently(t *testing.T) {
	f := newFixture(t)
	loc := saoPaulo(t)
	rule := "FREQ=DAILY;INTERVAL=2"
	task := f.createTask(t, "Regar plantas", &rule, dateIn(loc, "2026-11-30"))

	ctx := context.Background()
	g := f.generator()

	var wg sync.WaitGroup
	errs := make([]error, 3)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = g.Run(ctx)
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}

	got := f.occurrences(t, task.ID)
	// Window is today-7 .. today+56 (2026-11-23 .. 2027-01-25) and the rule is
	// every other day from 2026-11-30: 29 dates, none before dtstart.
	if len(got) != 29 {
		t.Fatalf("got %d occurrences, want 29", len(got))
	}
	seen := map[string]bool{}
	for _, occ := range got {
		key := occ.DueOn.Format(time.DateOnly)
		if seen[key] {
			t.Fatalf("duplicated occurrence on %s", key)
		}
		seen[key] = true
	}
}

func TestRunSkipsInactiveTasks(t *testing.T) {
	f := newFixture(t)
	loc := saoPaulo(t)
	rule := "FREQ=DAILY"
	task := f.createTask(t, "Tarefa antiga", &rule, dateIn(loc, "2026-11-30"))

	if _, err := f.q.DeactivateTask(context.Background(), db.DeactivateTaskParams{
		HouseholdID: f.hh.ID,
		ID:          task.ID,
	}); err != nil {
		t.Fatalf("deactivate task: %v", err)
	}

	if err := f.generator().Run(context.Background()); err != nil {
		t.Fatalf("run: %v", err)
	}
	if got := f.occurrences(t, task.ID); len(got) != 0 {
		t.Fatalf("inactive task got %d occurrences, want 0", len(got))
	}
}

func TestOneOffTaskGetsSingleOccurrence(t *testing.T) {
	f := newFixture(t)
	loc := saoPaulo(t)
	task := f.createTask(t, "Trocar lâmpada", nil, dateIn(loc, "2026-12-01"))

	g := f.generator()
	ctx := context.Background()
	if err := g.Run(ctx); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if err := g.Run(ctx); err != nil {
		t.Fatalf("second run: %v", err)
	}

	got := f.occurrences(t, task.ID)
	if len(got) != 1 {
		t.Fatalf("got %d occurrences, want 1", len(got))
	}
	if due := got[0].DueOn.Format(time.DateOnly); due != "2026-12-01" {
		t.Fatalf("occurrence due_on = %s, want 2026-12-01", due)
	}
}

func TestRunBackfillsPastDtstartOnFirstGeneration(t *testing.T) {
	f := newFixture(t)
	loc := saoPaulo(t)
	rule := "FREQ=MONTHLY;INTERVAL=6"
	// 400 days before the fixed clock.
	task := f.createTask(t, "Trocar filtro", &rule, dateIn(loc, "2025-10-26"))

	g := f.generator()
	ctx := context.Background()
	if err := g.Run(ctx); err != nil {
		t.Fatalf("first run: %v", err)
	}

	got := f.occurrences(t, task.ID)
	if len(got) < 3 {
		t.Fatalf("got %d occurrences, want at least 3: %v", len(got), got)
	}

	seen := make(map[string]bool, len(got))
	for _, occ := range got {
		seen[occ.DueOn.Format(time.DateOnly)] = true
	}
	for _, want := range []string{"2025-10-26", "2026-04-26", "2026-10-26"} {
		if !seen[want] {
			t.Errorf("missing backfilled occurrence %s (got %v)", want, seen)
		}
	}

	if err := g.Run(ctx); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if again := f.occurrences(t, task.ID); len(again) != len(got) {
		t.Fatalf("second run changed the count: %d -> %d", len(got), len(again))
	}
}

func TestSyncTaskRegeneratesOnlyFuturePending(t *testing.T) {
	f := newFixture(t)
	loc := saoPaulo(t)
	ctx := context.Background()

	monday := "FREQ=WEEKLY;BYDAY=MO"
	task := f.createTask(t, "Limpeza", &monday, dateIn(loc, "2026-11-30"))

	g := f.generator()
	if err := g.Run(ctx); err != nil {
		t.Fatalf("run: %v", err)
	}

	// History: 2026-12-07 is completed and must survive the edit.
	var doneID uuid.UUID
	for _, occ := range f.occurrences(t, task.ID) {
		if occ.DueOn.Format(time.DateOnly) == "2026-12-07" {
			doneID = occ.ID
		}
	}
	if doneID == uuid.Nil {
		t.Fatal("occurrence for 2026-12-07 not materialized")
	}
	if _, err := f.q.CompleteOccurrence(ctx, db.CompleteOccurrenceParams{
		HouseholdID: f.hh.ID,
		ID:          doneID,
		CompletedBy: &f.user.ID,
		Note:        "",
	}); err != nil {
		t.Fatalf("complete occurrence: %v", err)
	}

	tuesday := "FREQ=WEEKLY;BYDAY=TU"
	if _, err := f.q.UpdateTask(ctx, db.UpdateTaskParams{
		HouseholdID: f.hh.ID,
		ID:          task.ID,
		Title:       task.Title,
		Notes:       task.Notes,
		Category:    task.Category,
		Rrule:       &tuesday,
		Dtstart:     task.Dtstart,
	}); err != nil {
		t.Fatalf("update task: %v", err)
	}

	if err := g.SyncTask(ctx, f.hh.ID, task.ID); err != nil {
		t.Fatalf("sync task: %v", err)
	}

	got := f.occurrences(t, task.ID)
	status := make(map[string]string, len(got))
	for _, occ := range got {
		status[occ.DueOn.Format(time.DateOnly)] = occ.Status
	}

	if status["2026-12-07"] != "done" {
		t.Errorf("completed occurrence lost its status: %q", status["2026-12-07"])
	}
	if _, ok := status["2026-12-14"]; ok {
		t.Error("old pending Monday occurrence was not removed")
	}

	for key, st := range status {
		if st != "pending" {
			continue
		}
		d := dateIn(loc, key)
		if d.Weekday() != time.Tuesday {
			t.Errorf("pending occurrence %s is not a Tuesday", key)
		}
	}
}

func TestSyncTaskRejectsUnknownTask(t *testing.T) {
	f := newFixture(t)
	err := f.generator().SyncTask(context.Background(), f.hh.ID, uuid.Must(uuid.NewV7()))
	if !errors.Is(err, ErrTaskNotFound) {
		t.Fatalf("SyncTask = %v, want ErrTaskNotFound", err)
	}
}

func TestOccurrenceDatesCapsBackfill(t *testing.T) {
	loc := saoPaulo(t)
	rule := "FREQ=DAILY"
	// Ten years of daily history: only the most recent 366 dates survive.
	start := dateIn(loc, "2016-11-30")
	today := dateIn(loc, "2026-11-30")

	dates, err := occurrenceDates(&rule, start, today, loc, true)
	if err != nil {
		t.Fatalf("occurrenceDates: %v", err)
	}
	if len(dates) != MaxBackfillPerTask {
		t.Fatalf("got %d dates, want %d", len(dates), MaxBackfillPerTask)
	}
	if last := dates[len(dates)-1].Format(time.DateOnly); last != "2027-01-25" {
		t.Fatalf("last date = %s, want 2027-01-25", last)
	}
	if first := dates[0].Format(time.DateOnly); first == "2016-11-30" {
		t.Fatal("backfill was not capped")
	}
}
