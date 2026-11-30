package server_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kraven_pedra/casa-rotinas/internal/auth"
	"github.com/kraven_pedra/casa-rotinas/internal/db"
)

type assigneeJSON struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

type subjectJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type taskJSON struct {
	ID        string        `json:"id"`
	Title     string        `json:"title"`
	Notes     string        `json:"notes"`
	Category  string        `json:"category"`
	Assignee  *assigneeJSON `json:"assignee"`
	Subject   *subjectJSON  `json:"subject"`
	Rrule     *string       `json:"rrule"`
	Dtstart   string        `json:"dtstart"`
	DueTime   *string       `json:"due_time"`
	Active    bool          `json:"active"`
	CreatedBy string        `json:"created_by"`
}

type taskListJSON struct {
	Items      []taskJSON `json:"items"`
	NextCursor *string    `json:"next_cursor"`
}

func createTask(t *testing.T, h http.Handler, cookie *http.Cookie, body map[string]any) taskJSON {
	t.Helper()
	rec := call(t, h, http.MethodPost, "/api/v1/tasks", body, cookie, true)
	mustStatus(t, rec, http.StatusCreated)
	return decode[taskJSON](t, rec)
}

// seedHouseholdUser creates a second household with one member, so tests can
// prove that tenancy never leaks across households.
func seedHouseholdUser(t *testing.T, pool *pgxpool.Pool, email string) db.User {
	t.Helper()
	ctx := context.Background()
	q := db.New(pool)

	hh, err := q.CreateHousehold(ctx, db.CreateHouseholdParams{
		ID:       uuid.Must(uuid.NewV7()),
		Name:     "Outra casa",
		Timezone: "America/Sao_Paulo",
	})
	if err != nil {
		t.Fatalf("create household: %v", err)
	}

	hash, err := auth.HashPassword("senha-forte-123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	user, err := q.CreateUser(ctx, db.CreateUserParams{
		ID:           uuid.Must(uuid.NewV7()),
		Email:        email,
		PasswordHash: hash,
		DisplayName:  "Beto",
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

	return user
}

func loginAs(t *testing.T, h http.Handler, email, password string) *http.Cookie {
	t.Helper()
	rec := call(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    email,
		"password": password,
	}, nil, true)
	mustStatus(t, rec, http.StatusOK)
	return sid(t, rec)
}

func countOccurrences(t *testing.T, pool *pgxpool.Pool, taskID string) int {
	t.Helper()
	id, err := uuid.Parse(taskID)
	if err != nil {
		t.Fatalf("parse task id: %v", err)
	}

	var count int
	if err := pool.QueryRow(context.Background(),
		"SELECT count(*) FROM task_occurrences WHERE task_id = $1", id,
	).Scan(&count); err != nil {
		t.Fatalf("count occurrences: %v", err)
	}
	return count
}

func TestCreateTaskMaterializesOccurrences(t *testing.T) {
	h, pool := newHandlerWithPool(t)
	cookie := setupOwner(t, h)

	task := createTask(t, h, cookie, map[string]any{
		"title":    "Limpeza semanal",
		"category": "chore",
		"rrule":    "FREQ=WEEKLY;BYDAY=MO",
		"dtstart":  "2026-11-30",
	})

	if task.Rrule == nil || *task.Rrule != "FREQ=WEEKLY;BYDAY=MO" {
		t.Fatalf("rrule = %v", task.Rrule)
	}
	if task.Dtstart != "2026-11-30" {
		t.Fatalf("dtstart = %q", task.Dtstart)
	}
	if !task.Active {
		t.Fatal("new task must be active")
	}
	if task.Assignee != nil || task.Subject != nil {
		t.Fatalf("unexpected assignee/subject: %#v %#v", task.Assignee, task.Subject)
	}

	// 2026-11-30 .. 2027-01-25 has nine Mondays.
	if got := countOccurrences(t, pool, task.ID); got != 9 {
		t.Fatalf("occurrences = %d, want 9", got)
	}

	rec := call(t, h, http.MethodGet, "/api/v1/tasks", nil, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	list := decode[taskListJSON](t, rec)
	if len(list.Items) != 1 || list.Items[0].ID != task.ID {
		t.Fatalf("unexpected list: %#v", list)
	}
	if list.NextCursor != nil {
		t.Fatalf("next_cursor = %v, want null", *list.NextCursor)
	}
}

func TestCreateTaskValidation(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	cases := []struct {
		name  string
		body  map[string]any
		field string
	}{
		{"missing title", map[string]any{"dtstart": "2026-11-30"}, "title"},
		{"blank title", map[string]any{"title": "   ", "dtstart": "2026-11-30"}, "title"},
		{"missing dtstart", map[string]any{"title": "X"}, "dtstart"},
		{"bad dtstart", map[string]any{"title": "X", "dtstart": "30/11/2026"}, "dtstart"},
		{"bad category", map[string]any{"title": "X", "dtstart": "2026-11-30", "category": "finance"}, "category"},
		{"hourly", map[string]any{"title": "X", "dtstart": "2026-11-30", "rrule": "FREQ=HOURLY"}, "rrule"},
		{"garbage rrule", map[string]any{"title": "X", "dtstart": "2026-11-30", "rrule": "FREQ=WEEKLY;BYDAY=XX"}, "rrule"},
		{"bad due time", map[string]any{"title": "X", "dtstart": "2026-11-30", "due_time": "25:99"}, "due_time"},
		{"bad assignee", map[string]any{"title": "X", "dtstart": "2026-11-30", "assignee_id": "nope"}, "assignee_id"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := call(t, h, http.MethodPost, "/api/v1/tasks", tc.body, cookie, true)
			mustStatus(t, rec, http.StatusBadRequest)

			problem := decode[problemJSON](t, rec)
			if problem.Errors[tc.field] == "" {
				t.Fatalf("errors[%q] missing: %#v", tc.field, problem.Errors)
			}
		})
	}
}

func TestCreateTaskRejectsUnknownFields(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	rec := call(t, h, http.MethodPost, "/api/v1/tasks", map[string]any{
		"title":   "X",
		"dtstart": "2026-11-30",
		"bogus":   true,
	}, cookie, true)
	mustStatus(t, rec, http.StatusBadRequest)
}

func TestCreateTaskAssigneeMustBeHouseholdMember(t *testing.T) {
	h, pool := newHandlerWithPool(t)
	cookie := setupOwner(t, h)

	foreign := seedHouseholdUser(t, pool, "outra@example.com")

	rec := call(t, h, http.MethodPost, "/api/v1/tasks", map[string]any{
		"title":       "X",
		"dtstart":     "2026-11-30",
		"assignee_id": foreign.ID.String(),
	}, cookie, true)
	mustStatus(t, rec, http.StatusBadRequest)
	if problem := decode[problemJSON](t, rec); problem.Errors["assignee_id"] == "" {
		t.Fatalf("expected assignee_id error, got %#v", problem.Errors)
	}

	me := decode[sessionJSON](t, call(t, h, http.MethodGet, "/api/v1/me", nil, cookie, true))
	task := createTask(t, h, cookie, map[string]any{
		"title":       "X",
		"dtstart":     "2026-11-30",
		"assignee_id": me.User.ID,
	})
	if task.Assignee == nil || task.Assignee.ID != me.User.ID || task.Assignee.DisplayName != "Ana" {
		t.Fatalf("unexpected assignee: %#v", task.Assignee)
	}
}

func TestUpdateTaskRegeneratesOccurrences(t *testing.T) {
	h, pool := newHandlerWithPool(t)
	cookie := setupOwner(t, h)

	task := createTask(t, h, cookie, map[string]any{
		"title":    "Limpeza",
		"rrule":    "FREQ=WEEKLY;BYDAY=MO",
		"dtstart":  "2026-11-30",
		"due_time": "18:00",
	})

	rec := call(t, h, http.MethodPatch, "/api/v1/tasks/"+task.ID, map[string]any{
		"title": "Louça",
		"rrule": "FREQ=WEEKLY;BYDAY=TU",
	}, cookie, true)
	mustStatus(t, rec, http.StatusOK)

	updated := decode[taskJSON](t, rec)
	if updated.Title != "Louça" {
		t.Fatalf("title = %q", updated.Title)
	}
	if updated.Rrule == nil || *updated.Rrule != "FREQ=WEEKLY;BYDAY=TU" {
		t.Fatalf("rrule = %v", updated.Rrule)
	}
	if updated.DueTime == nil || *updated.DueTime != "18:00" {
		t.Fatalf("due_time was not preserved: %v", updated.DueTime)
	}
	if updated.Dtstart != "2026-11-30" {
		t.Fatalf("dtstart changed: %q", updated.Dtstart)
	}

	// Only future pending occurrences were regenerated, and all are Tuesdays now.
	var mondays int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM task_occurrences
		 WHERE status = 'pending' AND extract(isodow FROM due_on) <> 2`,
	).Scan(&mondays); err != nil {
		t.Fatalf("count non-Tuesday occurrences: %v", err)
	}
	if mondays != 0 {
		t.Fatalf("%d pending occurrences are not Tuesdays", mondays)
	}

	// An empty rrule turns the task into a one-off.
	rec = call(t, h, http.MethodPatch, "/api/v1/tasks/"+task.ID, map[string]any{
		"rrule": "",
	}, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	if cleared := decode[taskJSON](t, rec); cleared.Rrule != nil {
		t.Fatalf("rrule = %v, want null", *cleared.Rrule)
	}
}

func TestUpdateTaskNotFound(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	for _, path := range []string{
		"/api/v1/tasks/" + uuid.Must(uuid.NewV7()).String(),
		"/api/v1/tasks/not-a-uuid",
	} {
		rec := call(t, h, http.MethodPatch, path, map[string]any{"title": "X"}, cookie, true)
		mustStatus(t, rec, http.StatusNotFound)
	}
}

func TestDeleteTaskIsSoft(t *testing.T) {
	h, pool := newHandlerWithPool(t)
	cookie := setupOwner(t, h)

	task := createTask(t, h, cookie, map[string]any{
		"title":   "Tarefa",
		"dtstart": "2026-11-30",
	})

	rec := call(t, h, http.MethodDelete, "/api/v1/tasks/"+task.ID, nil, cookie, true)
	mustStatus(t, rec, http.StatusNoContent)

	// Still visible with active=all, gone from the default list.
	all := decode[taskListJSON](t, call(t, h, http.MethodGet, "/api/v1/tasks?active=all", nil, cookie, true))
	if len(all.Items) != 1 || all.Items[0].Active {
		t.Fatalf("unexpected active=all list: %#v", all.Items)
	}

	active := decode[taskListJSON](t, call(t, h, http.MethodGet, "/api/v1/tasks", nil, cookie, true))
	if len(active.Items) != 0 {
		t.Fatalf("inactive task is still listed: %#v", active.Items)
	}

	// Occurrences are history and survive the soft delete.
	if got := countOccurrences(t, pool, task.ID); got != 1 {
		t.Fatalf("occurrences after delete = %d, want 1", got)
	}

	// Deleting twice is idempotent while the row exists.
	rec = call(t, h, http.MethodDelete, "/api/v1/tasks/"+task.ID, nil, cookie, true)
	mustStatus(t, rec, http.StatusNoContent)

	rec = call(t, h, http.MethodDelete, "/api/v1/tasks/"+uuid.Must(uuid.NewV7()).String(), nil, cookie, true)
	mustStatus(t, rec, http.StatusNotFound)
}

func TestListTasksFilters(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	createTask(t, h, cookie, map[string]any{"title": "A", "dtstart": "2026-11-30", "category": "chore"})
	createTask(t, h, cookie, map[string]any{"title": "B", "dtstart": "2026-11-30", "category": "health"})

	chores := decode[taskListJSON](t, call(t, h, http.MethodGet, "/api/v1/tasks?category=chore", nil, cookie, true))
	if len(chores.Items) != 1 || chores.Items[0].Title != "A" {
		t.Fatalf("unexpected chores: %#v", chores.Items)
	}

	rec := call(t, h, http.MethodGet, "/api/v1/tasks?category=nope", nil, cookie, true)
	mustStatus(t, rec, http.StatusBadRequest)

	rec = call(t, h, http.MethodGet, "/api/v1/tasks?active=maybe", nil, cookie, true)
	mustStatus(t, rec, http.StatusBadRequest)
}

func TestTasksAreScopedToHousehold(t *testing.T) {
	h, pool := newHandlerWithPool(t)
	cookie := setupOwner(t, h)

	task := createTask(t, h, cookie, map[string]any{"title": "Segredo", "dtstart": "2026-11-30"})

	seedHouseholdUser(t, pool, "outra@example.com")
	other := loginAs(t, h, "outra@example.com", "senha-forte-123")

	list := decode[taskListJSON](t, call(t, h, http.MethodGet, "/api/v1/tasks?active=all", nil, other, true))
	if len(list.Items) != 0 {
		t.Fatalf("other household sees tasks: %#v", list.Items)
	}

	for _, req := range []struct {
		method string
		body   map[string]any
	}{
		{http.MethodGet, nil},
		{http.MethodPatch, map[string]any{"title": "Invadida"}},
		{http.MethodDelete, nil},
	} {
		rec := call(t, h, req.method, "/api/v1/tasks/"+task.ID, req.body, other, true)
		mustStatus(t, rec, http.StatusNotFound)
	}

	// The owner still sees an untouched task.
	got := decode[taskJSON](t, call(t, h, http.MethodGet, "/api/v1/tasks/"+task.ID, nil, cookie, true))
	if got.Title != "Segredo" || !got.Active {
		t.Fatalf("task was modified by another household: %#v", got)
	}
}

func TestTasksRequireAuthentication(t *testing.T) {
	h := newHandler(t)

	for _, path := range []string{"/api/v1/tasks", "/api/v1/tasks/" + uuid.Must(uuid.NewV7()).String()} {
		rec := call(t, h, http.MethodGet, path, nil, nil, true)
		mustStatus(t, rec, http.StatusUnauthorized)
	}
}

// joinHousehold invites a second member into the owner's household and returns
// their session cookie.
func joinHousehold(t *testing.T, h http.Handler, owner *http.Cookie, email, name string) *http.Cookie {
	t.Helper()

	created := call(t, h, http.MethodPost, "/api/v1/invitations",
		map[string]string{"email": email}, owner, true)
	mustStatus(t, created, http.StatusCreated)

	invite := decode[inviteJSON](t, created)
	token := invite.URL[strings.LastIndex(invite.URL, "/")+1:]

	accepted := call(t, h, http.MethodPost, "/api/v1/invitations/"+token+"/accept",
		map[string]string{"display_name": name, "password": "senha-forte-123"}, nil, true)
	mustStatus(t, accepted, http.StatusOK)

	return sid(t, accepted)
}

func TestBothMembersShareTheSameTasks(t *testing.T) {
	h := newHandler(t)
	owner := setupOwner(t, h)

	me := decode[sessionJSON](t, call(t, h, http.MethodGet, "/api/v1/me", nil, owner, true))
	task := createTask(t, h, owner, map[string]any{
		"title":       "Limpeza semanal",
		"dtstart":     "2026-11-30",
		"rrule":       "FREQ=WEEKLY;BYDAY=MO",
		"assignee_id": me.User.ID,
	})

	member := joinHousehold(t, h, owner, "bia@example.com", "Bia")

	// The member sees the same task and the same occurrence.
	list := decode[taskListJSON](t, call(t, h, http.MethodGet, "/api/v1/tasks", nil, member, true))
	if len(list.Items) != 1 || list.Items[0].ID != task.ID {
		t.Fatalf("member does not see the owner's task: %#v", list.Items)
	}

	today := listOccurrences(t, h, member, "?bucket=today")
	if len(today.Items) != 1 {
		t.Fatalf("member sees %d occurrences today, want 1", len(today.Items))
	}

	// Completion records who actually did it, not who created the task.
	rec := call(t, h, http.MethodPost, "/api/v1/occurrences/"+today.Items[0].ID+"/complete",
		map[string]any{}, member, true)
	mustStatus(t, rec, http.StatusOK)
	if done := decode[occurrenceJSON](t, rec); done.CompletedBy == nil || done.CompletedBy.DisplayName != "Bia" {
		t.Fatalf("completed_by = %#v", done.CompletedBy)
	}

	// The owner sees the completion in the same task history.
	history := decode[occurrenceListJSON](t,
		call(t, h, http.MethodGet, "/api/v1/tasks/"+task.ID+"/occurrences", nil, owner, true))

	var completed *occurrenceJSON
	for i := range history.Items {
		if history.Items[i].Status == "done" {
			completed = &history.Items[i]
		}
	}
	if completed == nil {
		t.Fatalf("no completed occurrence in the owner history: %#v", history.Items)
	}
	if completed.DueOn != "2026-11-30" {
		t.Fatalf("completed occurrence due_on = %s", completed.DueOn)
	}
	if completed.CompletedBy == nil || completed.CompletedBy.DisplayName != "Bia" {
		t.Fatalf("owner history completed_by = %#v", completed.CompletedBy)
	}
}
