package tasks

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kraven_pedra/casa-rotinas/internal/db"
	"github.com/kraven_pedra/casa-rotinas/internal/httpx"
	"github.com/kraven_pedra/casa-rotinas/internal/identity"
)

// Categories is the closed set accepted by tasks.category.
var Categories = []string{"chore", "maintenance", "health", "other"}

const (
	maxTitleLen = 120
	maxNotesLen = 2000
)

// Syncer regenerates a task's occurrences after the task changes. It is
// implemented by the occurrences generator; the interface lives here so this
// package does not depend on it.
type Syncer interface {
	SyncTask(ctx context.Context, householdID, taskID uuid.UUID) error
}

// Handler serves the task endpoints.
type Handler struct {
	q      *db.Queries
	syncer Syncer
	log    *slog.Logger
	now    func() time.Time
}

// NewHandler wires the task HTTP layer. now may be nil outside tests.
func NewHandler(q *db.Queries, syncer Syncer, log *slog.Logger, now func() time.Time) *Handler {
	if now == nil {
		now = time.Now
	}
	return &Handler{q: q, syncer: syncer, log: log, now: now}
}

type memberRef struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

type subjectRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type taskView struct {
	ID        string      `json:"id"`
	Title     string      `json:"title"`
	Notes     string      `json:"notes"`
	Category  string      `json:"category"`
	Assignee  *memberRef  `json:"assignee"`
	Subject   *subjectRef `json:"subject"`
	Rrule     *string     `json:"rrule"`
	Dtstart   string      `json:"dtstart"`
	DueTime   *string     `json:"due_time"`
	Active    bool        `json:"active"`
	CreatedBy string      `json:"created_by"`
	CreatedAt string      `json:"created_at"`
}

// List returns the household's tasks. Defaults to active tasks only.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())
	query := r.URL.Query()

	params := db.ListTasksParams{HouseholdID: id.HouseholdID}
	v := httpx.Validate{}

	if category := strings.TrimSpace(query.Get("category")); category != "" {
		if !validCategory(category) {
			v.Add("category", "categoria inválida", true)
		} else {
			params.Category = &category
		}
	}

	switch active := strings.TrimSpace(query.Get("active")); active {
	case "", "true":
		value := true
		params.Active = &value
	case "false":
		value := false
		params.Active = &value
	case "all":
		params.Active = nil
	default:
		v.Add("active", "use true, false ou all", true)
	}

	if raw := strings.TrimSpace(query.Get("subject_id")); raw != "" {
		subjectID, err := uuid.Parse(raw)
		if err != nil {
			v.Add("subject_id", "assunto inválido", true)
		} else {
			params.SubjectID = &subjectID
		}
	}

	if err := v.Err(); err != nil {
		_ = httpx.WriteBadRequest(w, r, err)
		return
	}

	rows, err := h.q.ListTasks(r.Context(), params)
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	items := make([]taskView, 0, len(rows))
	for _, row := range rows {
		items = append(items, taskViewFrom(row.Task, row.SubjectName, row.AssigneeName))
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"items":       items,
		"next_cursor": nil,
	})
}

// Get returns a single task.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	taskID, ok := pathID(w, r)
	if !ok {
		return
	}

	row, err := h.q.GetTask(r.Context(), db.GetTaskParams{
		HouseholdID: id.HouseholdID,
		ID:          taskID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, taskViewFrom(row.Task, row.SubjectName, row.AssigneeName))
}

// Create stores a task and materializes its occurrences immediately.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	var body taskPayload
	if err := httpx.BindInto(w, r, &body); err != nil {
		if !httpx.WriteBadRequest(w, r, err) {
			httpx.Internal(w, r, h.log, err)
		}
		return
	}

	input, err := h.resolve(r.Context(), id, body, nil)
	if err != nil {
		if httpx.WriteBadRequest(w, r, err) {
			return
		}
		httpx.Internal(w, r, h.log, err)
		return
	}

	taskID, err := uuid.NewV7()
	if err != nil {
		httpx.Internal(w, r, h.log, fmt.Errorf("new task id: %w", err))
		return
	}

	if _, err := h.q.CreateTask(r.Context(), db.CreateTaskParams{
		ID:          taskID,
		HouseholdID: id.HouseholdID,
		Title:       input.title,
		Notes:       input.notes,
		Category:    input.category,
		AssigneeID:  input.assignee,
		SubjectID:   input.subject,
		Rrule:       input.rrule,
		Dtstart:     input.dtstart,
		DueTime:     input.dueTime,
		CreatedBy:   id.UserID,
	}); err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	// The task exists from here on. A failure to materialize is logged instead of
	// failing the request: the boot/ticker job fills the gap and a retry would
	// create a duplicate task.
	h.sync(r.Context(), id.HouseholdID, taskID)

	row, err := h.q.GetTask(r.Context(), db.GetTaskParams{
		HouseholdID: id.HouseholdID,
		ID:          taskID,
	})
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, taskViewFrom(row.Task, row.SubjectName, row.AssigneeName))
}

// Update patches a task and regenerates its future pending occurrences.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	taskID, ok := pathID(w, r)
	if !ok {
		return
	}

	base, err := h.q.GetTask(r.Context(), db.GetTaskParams{
		HouseholdID: id.HouseholdID,
		ID:          taskID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	var body taskPayload
	if err := httpx.BindInto(w, r, &body); err != nil {
		if !httpx.WriteBadRequest(w, r, err) {
			httpx.Internal(w, r, h.log, err)
		}
		return
	}

	input, err := h.resolve(r.Context(), id, body, &base.Task)
	if err != nil {
		if httpx.WriteBadRequest(w, r, err) {
			return
		}
		httpx.Internal(w, r, h.log, err)
		return
	}

	rows, err := h.q.UpdateTask(r.Context(), db.UpdateTaskParams{
		HouseholdID: id.HouseholdID,
		ID:          taskID,
		Title:       input.title,
		Notes:       input.notes,
		Category:    input.category,
		AssigneeID:  input.assignee,
		SubjectID:   input.subject,
		Rrule:       input.rrule,
		Dtstart:     input.dtstart,
		DueTime:     input.dueTime,
	})
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}
	if rows == 0 {
		httpx.NotFound(w, r)
		return
	}

	h.sync(r.Context(), id.HouseholdID, taskID)

	row, err := h.q.GetTask(r.Context(), db.GetTaskParams{
		HouseholdID: id.HouseholdID,
		ID:          taskID,
	})
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, taskViewFrom(row.Task, row.SubjectName, row.AssigneeName))
}

// Delete deactivates a task. Occurrences are history and stay untouched.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	taskID, ok := pathID(w, r)
	if !ok {
		return
	}

	rows, err := h.q.DeactivateTask(r.Context(), db.DeactivateTaskParams{
		HouseholdID: id.HouseholdID,
		ID:          taskID,
	})
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}
	if rows == 0 {
		httpx.NotFound(w, r)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) sync(ctx context.Context, householdID, taskID uuid.UUID) {
	if h.syncer == nil {
		return
	}
	if err := h.syncer.SyncTask(ctx, householdID, taskID); err != nil {
		h.log.Error("sync task occurrences",
			slog.String("household_id", householdID.String()),
			slog.String("task_id", taskID.String()),
			slog.String("error", err.Error()),
		)
	}
}

type taskPayload struct {
	Title      *string `json:"title"`
	Notes      *string `json:"notes"`
	Category   *string `json:"category"`
	AssigneeID *string `json:"assignee_id"`
	SubjectID  *string `json:"subject_id"`
	Rrule      *string `json:"rrule"`
	Dtstart    *string `json:"dtstart"`
	DueTime    *string `json:"due_time"`
}

type resolvedTask struct {
	title    string
	notes    string
	category string
	assignee *uuid.UUID
	subject  *uuid.UUID
	rrule    *string
	dtstart  time.Time
	dueTime  pgtype.Time
}

// resolve merges the payload over base (nil when creating) and validates every
// field, keyed by its JSON name (AGENTS.md R11).
func (h *Handler) resolve(
	ctx context.Context,
	id identity.Identity,
	body taskPayload,
	base *db.Task,
) (resolvedTask, error) {
	out := resolvedTask{}
	v := httpx.Validate{}

	loc, err := time.LoadLocation(id.Timezone)
	if err != nil {
		return out, fmt.Errorf("load household timezone %q: %w", id.Timezone, err)
	}

	// Title.
	switch {
	case body.Title != nil:
		out.title = strings.TrimSpace(*body.Title)
		v.Add("title", "informe o título", out.title == "")
		v.Add("title", "máximo de 120 caracteres", len([]rune(out.title)) > maxTitleLen)
	case base != nil:
		out.title = base.Title
	default:
		v.Add("title", "informe o título", true)
	}

	// Notes.
	if body.Notes != nil {
		out.notes = strings.TrimSpace(*body.Notes)
		v.Add("notes", "máximo de 2000 caracteres", len([]rune(out.notes)) > maxNotesLen)
	} else if base != nil {
		out.notes = base.Notes
	}

	// Category.
	switch {
	case body.Category != nil:
		out.category = strings.TrimSpace(*body.Category)
		v.Add("category", "categoria inválida", !validCategory(out.category))
	case base != nil:
		out.category = base.Category
	default:
		out.category = "chore"
	}

	// Start date. A one-off task still needs one, so it is required on create.
	switch {
	case body.Dtstart != nil:
		raw := strings.TrimSpace(*body.Dtstart)
		parsed, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			v.Add("dtstart", "use o formato AAAA-MM-DD", true)
		} else {
			out.dtstart = parsed
		}
	case base != nil:
		out.dtstart = base.Dtstart
	default:
		v.Add("dtstart", "informe a data da primeira ocorrência", true)
	}

	// Recurrence. An empty string turns the task into a one-off.
	if body.Rrule != nil {
		raw := strings.TrimSpace(*body.Rrule)
		if raw == "" {
			out.rrule = nil
		} else {
			out.rrule = &raw
			if out.dtstart.IsZero() {
				// dtstart already reported; validating against a zero date would
				// produce a misleading second error.
			} else if err := Validate(raw, out.dtstart, loc); err != nil {
				v.Add("rrule", err.Error(), true)
			}
		}
	} else if base != nil {
		out.rrule = base.Rrule
	}

	// Assignee: must be a member of this household.
	switch {
	case body.AssigneeID != nil:
		raw := strings.TrimSpace(*body.AssigneeID)
		if raw == "" {
			out.assignee = nil
		} else if memberID, err := uuid.Parse(raw); err != nil {
			v.Add("assignee_id", "membro inválido", true)
		} else {
			ok, err := h.q.IsHouseholdMember(ctx, db.IsHouseholdMemberParams{
				HouseholdID: id.HouseholdID,
				UserID:      memberID,
			})
			if err != nil {
				return out, fmt.Errorf("check assignee membership: %w", err)
			}
			if !ok {
				v.Add("assignee_id", "membro não encontrado", true)
			} else {
				out.assignee = &memberID
			}
		}
	case base != nil:
		out.assignee = base.AssigneeID
	}

	// Subject: must belong to this household (CRUD arrives in M3).
	switch {
	case body.SubjectID != nil:
		raw := strings.TrimSpace(*body.SubjectID)
		if raw == "" {
			out.subject = nil
		} else if subjectID, err := uuid.Parse(raw); err != nil {
			v.Add("subject_id", "assunto inválido", true)
		} else {
			ok, err := h.q.SubjectInHousehold(ctx, db.SubjectInHouseholdParams{
				HouseholdID: id.HouseholdID,
				ID:          subjectID,
			})
			if err != nil {
				return out, fmt.Errorf("check subject: %w", err)
			}
			if !ok {
				v.Add("subject_id", "assunto não encontrado", true)
			} else {
				out.subject = &subjectID
			}
		}
	case base != nil:
		out.subject = base.SubjectID
	}

	// Optional time of day, "HH:MM". An empty string clears it.
	if body.DueTime != nil {
		raw := strings.TrimSpace(*body.DueTime)
		if raw == "" {
			out.dueTime = pgtype.Time{}
		} else if parsed, err := parseDueTime(raw); err != nil {
			v.Add("due_time", "use o formato HH:MM", true)
		} else {
			out.dueTime = parsed
		}
	} else if base != nil {
		out.dueTime = base.DueTime
	}

	if err := v.Err(); err != nil {
		return out, err
	}
	return out, nil
}

func taskViewFrom(t db.Task, subjectName, assigneeName *string) taskView {
	view := taskView{
		ID:        t.ID.String(),
		Title:     t.Title,
		Notes:     t.Notes,
		Category:  t.Category,
		Rrule:     t.Rrule,
		Dtstart:   t.Dtstart.Format(time.DateOnly),
		DueTime:   DueTimeString(t.DueTime),
		Active:    t.Active,
		CreatedBy: t.CreatedBy.String(),
		CreatedAt: t.CreatedAt.UTC().Format(time.RFC3339),
	}
	if t.AssigneeID != nil && assigneeName != nil {
		view.Assignee = &memberRef{ID: t.AssigneeID.String(), DisplayName: *assigneeName}
	}
	if t.SubjectID != nil && subjectName != nil {
		view.Subject = &subjectRef{ID: t.SubjectID.String(), Name: *subjectName}
	}
	return view
}

// DueTimeString renders a time-of-day column as "HH:MM".
func DueTimeString(t pgtype.Time) *string {
	if !t.Valid {
		return nil
	}
	hours := t.Microseconds / 3_600_000_000
	minutes := (t.Microseconds / 60_000_000) % 60
	value := fmt.Sprintf("%02d:%02d", hours, minutes)
	return &value
}

func parseDueTime(raw string) (pgtype.Time, error) {
	parsed, err := time.Parse("15:04", raw)
	if err != nil {
		return pgtype.Time{}, err
	}
	hours, minutes, _ := parsed.Clock()
	return pgtype.Time{
		Microseconds: int64(hours)*3_600_000_000 + int64(minutes)*60_000_000,
		Valid:        true,
	}, nil
}

func validCategory(value string) bool {
	for _, category := range Categories {
		if category == value {
			return true
		}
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
