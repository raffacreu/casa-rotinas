package occurrences

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/kraven_pedra/casa-rotinas/internal/db"
	"github.com/kraven_pedra/casa-rotinas/internal/httpx"
	"github.com/kraven_pedra/casa-rotinas/internal/identity"
	"github.com/kraven_pedra/casa-rotinas/internal/tasks"
)

const (
	// ReopenWindow is how long a member may undo a completion (M1-tasks.md).
	ReopenWindow = 24 * time.Hour
	// UpcomingDays is the "Próximos 7 dias" horizon.
	UpcomingDays = 7
	// OverdueLookbackYears bounds the overdue bucket. Ten years is wider than any
	// backfill (366 dates) and keeps the query on the household index.
	OverdueLookbackYears = 10

	minSkipNoteLen = 3
	maxNoteLen     = 500
)

// Handler serves the occurrence endpoints.
type Handler struct {
	q   *db.Queries
	log *slog.Logger
	now func() time.Time
}

// NewHandler wires the occurrence HTTP layer. now may be nil outside tests.
func NewHandler(q *db.Queries, log *slog.Logger, now func() time.Time) *Handler {
	if now == nil {
		now = time.Now
	}
	return &Handler{q: q, log: log, now: now}
}

type memberRef struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

type subjectRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type taskRef struct {
	ID       string      `json:"id"`
	Title    string      `json:"title"`
	Category string      `json:"category"`
	DueTime  *string     `json:"due_time"`
	Assignee *memberRef  `json:"assignee"`
	Subject  *subjectRef `json:"subject"`
}

type occurrenceView struct {
	ID          string     `json:"id"`
	TaskID      string     `json:"task_id"`
	DueOn       string     `json:"due_on"`
	Status      string     `json:"status"`
	CompletedBy *memberRef `json:"completed_by"`
	CompletedAt *string    `json:"completed_at"`
	Note        string     `json:"note"`
	Task        taskRef    `json:"task"`
	DaysOverdue int        `json:"days_overdue"`
}

// List returns occurrences for the Today screen: today, overdue or upcoming.
// Without a bucket it honours from/to/status and defaults to the materialization
// window.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	loc, ok := h.location(w, r, id)
	if !ok {
		return
	}
	today := todayIn(loc, h.now())
	query := r.URL.Query()
	v := httpx.Validate{}

	params := db.ListOccurrencesParams{
		HouseholdID: id.HouseholdID,
		FromDueOn:   today.AddDate(0, 0, -WindowDaysBack),
		ToDueOn:     today.AddDate(0, 0, WindowDaysForward),
	}

	switch bucket := strings.TrimSpace(query.Get("bucket")); bucket {
	case "":
		if raw := strings.TrimSpace(query.Get("from")); raw != "" {
			if parsed, err := time.ParseInLocation(time.DateOnly, raw, loc); err != nil {
				v.Add("from", "use o formato AAAA-MM-DD", true)
			} else {
				params.FromDueOn = parsed
			}
		}
		if raw := strings.TrimSpace(query.Get("to")); raw != "" {
			if parsed, err := time.ParseInLocation(time.DateOnly, raw, loc); err != nil {
				v.Add("to", "use o formato AAAA-MM-DD", true)
			} else {
				params.ToDueOn = parsed
			}
		}
		if raw := strings.TrimSpace(query.Get("status")); raw != "" {
			if !validStatus(raw) {
				v.Add("status", "use pending, done ou skipped", true)
			} else {
				params.Status = &raw
			}
		}
	case "today":
		pending := "pending"
		params.FromDueOn, params.ToDueOn, params.Status = today, today, &pending
	case "overdue":
		pending := "pending"
		params.FromDueOn = today.AddDate(-OverdueLookbackYears, 0, 0)
		params.ToDueOn = today.AddDate(0, 0, -1)
		// TODO(M3): a skipped maintenance occurrence must stay visible as overdue
		// (SPEC.md §11). Today every skipped occurrence counts as handled.
		params.Status = &pending
	case "upcoming":
		pending := "pending"
		params.FromDueOn = today.AddDate(0, 0, 1)
		params.ToDueOn = today.AddDate(0, 0, UpcomingDays)
		params.Status = &pending
	default:
		v.Add("bucket", "use today, overdue ou upcoming", true)
	}

	if params.FromDueOn.After(params.ToDueOn) {
		v.Add("from", "a data inicial é posterior à data final", true)
	}
	if err := v.Err(); err != nil {
		_ = httpx.WriteBadRequest(w, r, err)
		return
	}

	rows, err := h.q.ListOccurrences(r.Context(), params)
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	items := make([]occurrenceView, 0, len(rows))
	for _, row := range rows {
		items = append(items, occurrenceViewFrom(row, today))
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"items":       items,
		"next_cursor": nil,
	})
}

// ListByTask returns a task's history, oldest first.
func (h *Handler) ListByTask(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	taskID, ok := pathID(w, r)
	if !ok {
		return
	}

	if _, err := h.q.GetTask(r.Context(), db.GetTaskParams{
		HouseholdID: id.HouseholdID,
		ID:          taskID,
	}); errors.Is(err, pgx.ErrNoRows) {
		httpx.NotFound(w, r)
		return
	} else if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	loc, ok := h.location(w, r, id)
	if !ok {
		return
	}
	today := todayIn(loc, h.now())
	query := r.URL.Query()
	v := httpx.Validate{}

	params := db.ListOccurrencesParams{
		HouseholdID: id.HouseholdID,
		TaskID:      &taskID,
		FromDueOn:   time.Date(1970, 1, 1, 0, 0, 0, 0, loc),
		ToDueOn:     time.Date(2100, 1, 1, 0, 0, 0, 0, loc),
	}

	if raw := strings.TrimSpace(query.Get("from")); raw != "" {
		if parsed, err := time.ParseInLocation(time.DateOnly, raw, loc); err != nil {
			v.Add("from", "use o formato AAAA-MM-DD", true)
		} else {
			params.FromDueOn = parsed
		}
	}
	if raw := strings.TrimSpace(query.Get("to")); raw != "" {
		if parsed, err := time.ParseInLocation(time.DateOnly, raw, loc); err != nil {
			v.Add("to", "use o formato AAAA-MM-DD", true)
		} else {
			params.ToDueOn = parsed
		}
	}
	if params.FromDueOn.After(params.ToDueOn) {
		v.Add("from", "a data inicial é posterior à data final", true)
	}
	if err := v.Err(); err != nil {
		_ = httpx.WriteBadRequest(w, r, err)
		return
	}

	rows, err := h.q.ListOccurrences(r.Context(), params)
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	items := make([]occurrenceView, 0, len(rows))
	for _, row := range rows {
		items = append(items, occurrenceViewFrom(row, today))
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"items":       items,
		"next_cursor": nil,
	})
}

// Complete marks an occurrence as done by the current member.
func (h *Handler) Complete(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	occID, ok := pathID(w, r)
	if !ok {
		return
	}

	var body struct {
		Note *string `json:"note"`
	}
	if err := httpx.BindInto(w, r, &body); err != nil {
		if !httpx.WriteBadRequest(w, r, err) {
			httpx.Internal(w, r, h.log, err)
		}
		return
	}

	note := ""
	if body.Note != nil {
		note = strings.TrimSpace(*body.Note)
	}

	v := httpx.Validate{}
	v.Add("note", "máximo de 500 caracteres", len([]rune(note)) > maxNoteLen)
	if err := v.Err(); err != nil {
		_ = httpx.WriteBadRequest(w, r, err)
		return
	}

	occ, ok := h.load(w, r, id, occID)
	if !ok {
		return
	}
	if occ.Status == "done" {
		httpx.Conflict(w, r, "esta ocorrência já foi concluída")
		return
	}

	completedAt := h.now().UTC()
	updated, err := h.q.CompleteOccurrence(r.Context(), db.CompleteOccurrenceParams{
		HouseholdID: id.HouseholdID,
		ID:          occ.ID,
		CompletedBy: &id.UserID,
		CompletedAt: &completedAt,
		Note:        note,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	h.writeOccurrence(w, r, id, updated)
}

// Skip marks an occurrence as skipped. A reason is mandatory (SPEC.md §6 D1).
func (h *Handler) Skip(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	occID, ok := pathID(w, r)
	if !ok {
		return
	}

	var body struct {
		Note *string `json:"note"`
	}
	if err := httpx.BindInto(w, r, &body); err != nil {
		if !httpx.WriteBadRequest(w, r, err) {
			httpx.Internal(w, r, h.log, err)
		}
		return
	}

	note := ""
	if body.Note != nil {
		note = strings.TrimSpace(*body.Note)
	}

	v := httpx.Validate{}
	v.Add("note", "informe o motivo (mínimo de 3 caracteres)", len([]rune(note)) < minSkipNoteLen)
	v.Add("note", "máximo de 500 caracteres", len([]rune(note)) > maxNoteLen)
	if err := v.Err(); err != nil {
		_ = httpx.WriteBadRequest(w, r, err)
		return
	}

	occ, ok := h.load(w, r, id, occID)
	if !ok {
		return
	}
	if occ.Status == "skipped" {
		httpx.Conflict(w, r, "esta ocorrência já foi pulada")
		return
	}

	completedAt := h.now().UTC()
	updated, err := h.q.SkipOccurrence(r.Context(), db.SkipOccurrenceParams{
		HouseholdID: id.HouseholdID,
		ID:          occ.ID,
		CompletedBy: &id.UserID,
		CompletedAt: &completedAt,
		Note:        note,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	h.writeOccurrence(w, r, id, updated)
}

// Reopen puts an occurrence back to pending within 24h of being handled.
func (h *Handler) Reopen(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	occID, ok := pathID(w, r)
	if !ok {
		return
	}

	occ, ok := h.load(w, r, id, occID)
	if !ok {
		return
	}
	if occ.Status == "pending" {
		httpx.Conflict(w, r, "esta ocorrência já está pendente")
		return
	}
	if occ.CompletedAt != nil && h.now().UTC().Sub(*occ.CompletedAt) > ReopenWindow {
		httpx.Conflict(w, r, "o prazo de 24 horas para reabrir expirou")
		return
	}

	updated, err := h.q.ReopenOccurrence(r.Context(), db.ReopenOccurrenceParams{
		HouseholdID: id.HouseholdID,
		ID:          occ.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	h.writeOccurrence(w, r, id, updated)
}

// load fetches an occurrence, answering 404 for another household's row.
func (h *Handler) load(
	w http.ResponseWriter,
	r *http.Request,
	id identity.Identity,
	occID uuid.UUID,
) (db.TaskOccurrence, bool) {
	occ, err := h.q.GetOccurrence(r.Context(), db.GetOccurrenceParams{
		HouseholdID: id.HouseholdID,
		ID:          occID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.NotFound(w, r)
		return db.TaskOccurrence{}, false
	}
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return db.TaskOccurrence{}, false
	}
	return occ, true
}

// writeOccurrence re-reads the updated row through the list query so every
// occurrence response has the same shape.
func (h *Handler) writeOccurrence(
	w http.ResponseWriter,
	r *http.Request,
	id identity.Identity,
	occ db.TaskOccurrence,
) {
	loc, ok := h.location(w, r, id)
	if !ok {
		return
	}

	rows, err := h.q.ListOccurrences(r.Context(), db.ListOccurrencesParams{
		HouseholdID: id.HouseholdID,
		TaskID:      &occ.TaskID,
		FromDueOn:   occ.DueOn,
		ToDueOn:     occ.DueOn,
	})
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	today := todayIn(loc, h.now())
	for _, row := range rows {
		if row.ID == occ.ID {
			httpx.WriteJSON(w, http.StatusOK, occurrenceViewFrom(row, today))
			return
		}
	}

	httpx.Internal(w, r, h.log, fmt.Errorf("occurrence %s not visible after write", occ.ID))
}

func (h *Handler) location(w http.ResponseWriter, r *http.Request, id identity.Identity) (*time.Location, bool) {
	loc, err := time.LoadLocation(id.Timezone)
	if err != nil {
		httpx.Internal(w, r, h.log, fmt.Errorf("load household timezone %q: %w", id.Timezone, err))
		return nil, false
	}
	return loc, true
}

func occurrenceViewFrom(row db.ListOccurrencesRow, today time.Time) occurrenceView {
	view := occurrenceView{
		ID:     row.ID.String(),
		TaskID: row.TaskID.String(),
		DueOn:  row.DueOn.Format(time.DateOnly),
		Status: row.Status,
		Note:   row.Note,
		Task: taskRef{
			ID:       row.TaskID.String(),
			Title:    row.TaskTitle,
			Category: row.TaskCategory,
			DueTime:  tasks.DueTimeString(row.TaskDueTime),
		},
	}

	if row.CompletedAt != nil {
		formatted := row.CompletedAt.UTC().Format(time.RFC3339)
		view.CompletedAt = &formatted
	}
	if row.CompletedByID != nil && row.CompletedByName != nil {
		view.CompletedBy = &memberRef{ID: row.CompletedByID.String(), DisplayName: *row.CompletedByName}
	}
	if row.AssigneeID != nil && row.AssigneeName != nil {
		view.Task.Assignee = &memberRef{ID: row.AssigneeID.String(), DisplayName: *row.AssigneeName}
	}
	if row.SubjectID != nil && row.SubjectName != nil {
		view.Task.Subject = &subjectRef{ID: row.SubjectID.String(), Name: *row.SubjectName}
	}
	if row.Status == "pending" {
		if days := daysBetween(row.DueOn, today); days > 0 {
			view.DaysOverdue = days
		}
	}

	return view
}

// daysBetween counts calendar days from one date to another, ignoring the time
// of day and any location difference.
func daysBetween(from, to time.Time) int {
	start := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	end := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC)
	return int(end.Sub(start).Hours() / 24)
}

func validStatus(value string) bool {
	switch value {
	case "pending", "done", "skipped":
		return true
	}
	return false
}

// pathID parses the {id} path value, answering 404 when it is not a UUID.
func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.NotFound(w, r)
		return uuid.Nil, false
	}
	return id, true
}
