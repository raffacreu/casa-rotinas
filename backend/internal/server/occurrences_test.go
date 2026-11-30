package server_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
)

type taskRefJSON struct {
	ID       string        `json:"id"`
	Title    string        `json:"title"`
	Category string        `json:"category"`
	DueTime  *string       `json:"due_time"`
	Assignee *assigneeJSON `json:"assignee"`
	Subject  *subjectJSON  `json:"subject"`
}

type occurrenceJSON struct {
	ID          string        `json:"id"`
	TaskID      string        `json:"task_id"`
	DueOn       string        `json:"due_on"`
	Status      string        `json:"status"`
	CompletedBy *assigneeJSON `json:"completed_by"`
	CompletedAt *string       `json:"completed_at"`
	Note        string        `json:"note"`
	Task        taskRefJSON   `json:"task"`
	DaysOverdue int           `json:"days_overdue"`
}

type occurrenceListJSON struct {
	Items      []occurrenceJSON `json:"items"`
	NextCursor *string          `json:"next_cursor"`
}

func listOccurrences(t *testing.T, h http.Handler, cookie *http.Cookie, query string) occurrenceListJSON {
	t.Helper()
	rec := call(t, h, http.MethodGet, "/api/v1/occurrences"+query, nil, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	return decode[occurrenceListJSON](t, rec)
}

// occurrenceByDueOn finds an occurrence in a bucket by its due date.
func occurrenceByDueOn(t *testing.T, list occurrenceListJSON, dueOn string) occurrenceJSON {
	t.Helper()
	for _, item := range list.Items {
		if item.DueOn == dueOn {
			return item
		}
	}
	t.Fatalf("no occurrence due on %s in %#v", dueOn, list.Items)
	return occurrenceJSON{}
}

func TestTodayBuckets(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	createTask(t, h, cookie, map[string]any{
		"title":    "Limpeza",
		"category": "chore",
		"rrule":    "FREQ=WEEKLY;BYDAY=MO",
		"dtstart":  "2026-11-30",
	})
	createTask(t, h, cookie, map[string]any{
		"title":   "Conta atrasada",
		"dtstart": "2026-11-27",
	})
	createTask(t, h, cookie, map[string]any{
		"title":   "Futuro",
		"dtstart": "2026-12-03",
	})
	createTask(t, h, cookie, map[string]any{
		"title":   "Filtro",
		"dtstart": "2025-10-26",
	})

	today := listOccurrences(t, h, cookie, "?bucket=today")
	if len(today.Items) != 1 {
		t.Fatalf("today bucket = %d items, want 1: %#v", len(today.Items), today.Items)
	}
	if item := today.Items[0]; item.Task.Title != "Limpeza" || item.DueOn != "2026-11-30" {
		t.Fatalf("unexpected today item: %#v", item)
	}
	if today.Items[0].DaysOverdue != 0 {
		t.Fatalf("today item must not be overdue")
	}
	if today.Items[0].Status != "pending" {
		t.Fatalf("today item status = %q", today.Items[0].Status)
	}

	overdue := listOccurrences(t, h, cookie, "?bucket=overdue")
	if len(overdue.Items) != 2 {
		t.Fatalf("overdue bucket = %d items, want 2: %#v", len(overdue.Items), overdue.Items)
	}
	if item := occurrenceByDueOn(t, overdue, "2026-11-27"); item.DaysOverdue != 3 {
		t.Fatalf("days_overdue = %d, want 3", item.DaysOverdue)
	}
	if item := occurrenceByDueOn(t, overdue, "2025-10-26"); item.DaysOverdue != 400 {
		t.Fatalf("days_overdue = %d, want 400", item.DaysOverdue)
	}

	upcoming := listOccurrences(t, h, cookie, "?bucket=upcoming")
	if len(upcoming.Items) != 2 {
		t.Fatalf("upcoming bucket = %d items, want 2: %#v", len(upcoming.Items), upcoming.Items)
	}
	occurrenceByDueOn(t, upcoming, "2026-12-03")
	occurrenceByDueOn(t, upcoming, "2026-12-07")
}

func TestCompleteFlow(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	task := createTask(t, h, cookie, map[string]any{
		"title":   "Trocar lâmpada",
		"dtstart": "2026-11-30",
	})

	before := listOccurrences(t, h, cookie, "?bucket=today")
	if len(before.Items) != 1 {
		t.Fatalf("today bucket = %d items, want 1", len(before.Items))
	}
	occ := before.Items[0]

	rec := call(t, h, http.MethodPost, "/api/v1/occurrences/"+occ.ID+"/complete", map[string]any{}, cookie, true)
	mustStatus(t, rec, http.StatusOK)

	done := decode[occurrenceJSON](t, rec)
	if done.Status != "done" {
		t.Fatalf("status = %q", done.Status)
	}
	if done.CompletedBy == nil || done.CompletedBy.DisplayName != "Ana" {
		t.Fatalf("completed_by = %#v", done.CompletedBy)
	}
	if done.CompletedAt == nil {
		t.Fatal("completed_at missing")
	}
	if done.Task.Title != "Trocar lâmpada" {
		t.Fatalf("task title = %q", done.Task.Title)
	}

	// Done items leave the Today bucket and show up in the task history.
	if after := listOccurrences(t, h, cookie, "?bucket=today"); len(after.Items) != 0 {
		t.Fatalf("today bucket still has %d items", len(after.Items))
	}

	history := listOccurrences(t, h, cookie, "?status=done")
	if len(history.Items) != 1 || history.Items[0].ID != occ.ID {
		t.Fatalf("unexpected done history: %#v", history.Items)
	}

	rec = call(t, h, http.MethodGet, "/api/v1/tasks/"+task.ID+"/occurrences", nil, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	taskHistory := decode[occurrenceListJSON](t, rec)
	if len(taskHistory.Items) != 1 || taskHistory.Items[0].Status != "done" {
		t.Fatalf("unexpected task history: %#v", taskHistory.Items)
	}

	// Completing twice is a conflict, not a silent overwrite.
	rec = call(t, h, http.MethodPost, "/api/v1/occurrences/"+occ.ID+"/complete", map[string]any{}, cookie, true)
	mustStatus(t, rec, http.StatusConflict)
}

func TestSkipRequiresReason(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	createTask(t, h, cookie, map[string]any{"title": "Lixo", "dtstart": "2026-11-30"})
	occ := listOccurrences(t, h, cookie, "?bucket=today").Items[0]

	for _, body := range []map[string]any{
		{},
		{"note": "  "},
		{"note": "ok"},
	} {
		rec := call(t, h, http.MethodPost, "/api/v1/occurrences/"+occ.ID+"/skip", body, cookie, true)
		mustStatus(t, rec, http.StatusBadRequest)
		if problem := decode[problemJSON](t, rec); problem.Errors["note"] == "" {
			t.Fatalf("expected note error for %#v", body)
		}
	}

	rec := call(t, h, http.MethodPost, "/api/v1/occurrences/"+occ.ID+"/skip",
		map[string]any{"note": "chovia"}, cookie, true)
	mustStatus(t, rec, http.StatusOK)

	skipped := decode[occurrenceJSON](t, rec)
	if skipped.Status != "skipped" || skipped.Note != "chovia" {
		t.Fatalf("unexpected skipped occurrence: %#v", skipped)
	}

	// Skipped items are handled: they leave the Today bucket.
	if today := listOccurrences(t, h, cookie, "?bucket=today"); len(today.Items) != 0 {
		t.Fatalf("today bucket still has %d items", len(today.Items))
	}

	rec = call(t, h, http.MethodPost, "/api/v1/occurrences/"+occ.ID+"/skip",
		map[string]any{"note": "chovia"}, cookie, true)
	mustStatus(t, rec, http.StatusConflict)
}

func TestReopenWindow(t *testing.T) {
	h, pool := newHandlerWithPool(t)
	cookie := setupOwner(t, h)

	createTask(t, h, cookie, map[string]any{"title": "Louça", "dtstart": "2026-11-30"})
	occ := listOccurrences(t, h, cookie, "?bucket=today").Items[0]

	rec := call(t, h, http.MethodPost, "/api/v1/occurrences/"+occ.ID+"/complete", map[string]any{"note": "feito"}, cookie, true)
	mustStatus(t, rec, http.StatusOK)

	rec = call(t, h, http.MethodPost, "/api/v1/occurrences/"+occ.ID+"/reopen", nil, cookie, true)
	mustStatus(t, rec, http.StatusOK)

	reopened := decode[occurrenceJSON](t, rec)
	if reopened.Status != "pending" {
		t.Fatalf("status = %q", reopened.Status)
	}
	if reopened.CompletedBy != nil || reopened.CompletedAt != nil || reopened.Note != "" {
		t.Fatalf("reopen left completion data behind: %#v", reopened)
	}

	rec = call(t, h, http.MethodPost, "/api/v1/occurrences/"+occ.ID+"/reopen", nil, cookie, true)
	mustStatus(t, rec, http.StatusConflict)

	// A completion older than 24h can no longer be undone.
	rec = call(t, h, http.MethodPost, "/api/v1/occurrences/"+occ.ID+"/complete", map[string]any{}, cookie, true)
	mustStatus(t, rec, http.StatusOK)

	occID, err := uuid.Parse(occ.ID)
	if err != nil {
		t.Fatalf("parse occurrence id: %v", err)
	}
	if _, err := pool.Exec(context.Background(),
		"UPDATE task_occurrences SET completed_at = $2 WHERE id = $1",
		occID, testClock.Add(-48*time.Hour),
	); err != nil {
		t.Fatalf("age the completion: %v", err)
	}

	rec = call(t, h, http.MethodPost, "/api/v1/occurrences/"+occ.ID+"/reopen", nil, cookie, true)
	mustStatus(t, rec, http.StatusConflict)
	if problem := decode[problemJSON](t, rec); problem.Detail == "" {
		t.Fatal("conflict must explain the reopen window")
	}
}

func TestOccurrencesAreScopedToHousehold(t *testing.T) {
	h, pool := newHandlerWithPool(t)
	cookie := setupOwner(t, h)

	task := createTask(t, h, cookie, map[string]any{"title": "Segredo", "dtstart": "2026-11-30"})
	occ := listOccurrences(t, h, cookie, "?bucket=today").Items[0]

	seedHouseholdUser(t, pool, "outra@example.com")
	other := loginAs(t, h, "outra@example.com", "senha-forte-123")

	if list := listOccurrences(t, h, other, "?bucket=today"); len(list.Items) != 0 {
		t.Fatalf("other household sees occurrences: %#v", list.Items)
	}
	if list := listOccurrences(t, h, other, "?from=2026-11-01&to=2026-12-31"); len(list.Items) != 0 {
		t.Fatalf("other household sees occurrences in range: %#v", list.Items)
	}

	for _, path := range []string{
		"/api/v1/occurrences/" + occ.ID + "/complete",
		"/api/v1/occurrences/" + occ.ID + "/skip",
		"/api/v1/occurrences/" + occ.ID + "/reopen",
	} {
		rec := call(t, h, http.MethodPost, path, map[string]any{"note": "tentativa"}, other, true)
		mustStatus(t, rec, http.StatusNotFound)
	}

	rec := call(t, h, http.MethodGet, "/api/v1/tasks/"+task.ID+"/occurrences", nil, other, true)
	mustStatus(t, rec, http.StatusNotFound)
}

func TestOccurrenceFiltersValidation(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	cases := []struct {
		query string
		field string
	}{
		{"?bucket=amanha", "bucket"},
		{"?status=feito", "status"},
		{"?from=30/11/2026", "from"},
		{"?to=2026-11-30&from=2026-12-01", "from"},
	}

	for _, tc := range cases {
		t.Run(tc.query, func(t *testing.T) {
			rec := call(t, h, http.MethodGet, "/api/v1/occurrences"+tc.query, nil, cookie, true)
			mustStatus(t, rec, http.StatusBadRequest)
			if problem := decode[problemJSON](t, rec); problem.Errors[tc.field] == "" {
				t.Fatalf("errors[%q] missing: %#v", tc.field, problem.Errors)
			}
		})
	}

	// A valid explicit range works and defaults to every status.
	createTask(t, h, cookie, map[string]any{"title": "X", "dtstart": "2026-11-30"})
	list := listOccurrences(t, h, cookie, "?from=2026-11-30&to=2026-11-30")
	if len(list.Items) != 1 {
		t.Fatalf("explicit range = %d items, want 1", len(list.Items))
	}
}

func TestOccurrenceActionsRequireAuthentication(t *testing.T) {
	h := newHandler(t)

	rec := call(t, h, http.MethodPost, "/api/v1/occurrences/"+uuid.Must(uuid.NewV7()).String()+"/complete", nil, nil, true)
	mustStatus(t, rec, http.StatusUnauthorized)

	rec = call(t, h, http.MethodGet, "/api/v1/occurrences", nil, nil, true)
	mustStatus(t, rec, http.StatusUnauthorized)
}

func TestOccurrenceNotFound(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	for _, path := range []string{
		"/api/v1/occurrences/" + uuid.Must(uuid.NewV7()).String() + "/complete",
		"/api/v1/occurrences/not-a-uuid/complete",
	} {
		rec := call(t, h, http.MethodPost, path, map[string]any{}, cookie, true)
		mustStatus(t, rec, http.StatusNotFound)
	}
}
