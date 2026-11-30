package shopping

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

	"github.com/kraven_pedra/casa-rotinas/internal/db"
	"github.com/kraven_pedra/casa-rotinas/internal/httpx"
	"github.com/kraven_pedra/casa-rotinas/internal/identity"
)

// Categories is the closed set accepted by shopping_items.category. It matches
// the CHECK constraint in migration 0003_shopping (M2-shopping.md).
var Categories = []string{
	"hortifruti", "açougue", "padaria", "mercearia",
	"limpeza", "higiene", "pet", "outros",
}

// Units is the closed set accepted by inventory_items.unit and
// shopping_items.unit (migration 0004_inventory).
var Units = []string{"un", "kg", "g", "l", "ml", "pack", "cx"}

const (
	maxNameLen     = 120
	maxQuantityLen = 40
)

// Handler serves the shopping list endpoints.
type Handler struct {
	q   *db.Queries
	log *slog.Logger
	now func() time.Time
}

// NewHandler wires the shopping HTTP layer. now may be nil outside tests.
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

type listView struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Status       string  `json:"status"`
	CreatedBy    string  `json:"created_by"`
	ArchivedAt   *string `json:"archived_at"`
	CreatedAt    string  `json:"created_at"`
	ItemCount    int32   `json:"item_count"`
	CheckedCount int32   `json:"checked_count"`
}

type itemView struct {
	ID            string     `json:"id"`
	ListID        string     `json:"list_id"`
	Name          string     `json:"name"`
	Quantity      *string    `json:"quantity"`
	QuantityValue *float64   `json:"quantity_value"`
	Unit          *string    `json:"unit"`
	Category      *string    `json:"category"`
	Position      int32      `json:"position"`
	Checked       bool       `json:"checked"`
	CheckedBy     *memberRef `json:"checked_by"`
	CheckedAt     *string    `json:"checked_at"`
	CreatedBy     memberRef  `json:"created_by"`
	CreatedAt     string     `json:"created_at"`
}

// List returns the household's lists, newest first. The default is the open
// lists; the UI shows the first one as the current list.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())
	v := httpx.Validate{}

	params := db.ListShoppingListsParams{HouseholdID: id.HouseholdID}
	switch status := strings.TrimSpace(r.URL.Query().Get("status")); status {
	case "", "open":
		value := "open"
		params.Status = &value
	case "archived":
		value := "archived"
		params.Status = &value
	case "all":
		params.Status = nil
	default:
		v.Add("status", "use open, archived ou all", true)
	}

	if err := v.Err(); err != nil {
		_ = httpx.WriteBadRequest(w, r, err)
		return
	}

	rows, err := h.q.ListShoppingLists(r.Context(), params)
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	items := make([]listView, 0, len(rows))
	for _, row := range rows {
		items = append(items, listView{
			ID:           row.ID.String(),
			Name:         row.Name,
			Status:       row.Status,
			CreatedBy:    row.CreatedBy.String(),
			ArchivedAt:   formatTime(row.ArchivedAt),
			CreatedAt:    formatTimeValue(row.CreatedAt),
			ItemCount:    row.ItemCount,
			CheckedCount: row.CheckedCount,
		})
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
}

// Get returns a single list with its progress counters.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	listID, ok := pathID(w, r)
	if !ok {
		return
	}

	list, err := h.q.GetShoppingList(r.Context(), db.GetShoppingListParams{
		HouseholdID: id.HouseholdID,
		ID:          listID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	view, err := h.view(r.Context(), list)
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, view)
}

// Create starts a new open list. Several open lists are allowed; the UI keeps
// showing the most recent one (M2-shopping.md).
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	var body listPayload
	if err := httpx.BindInto(w, r, &body); err != nil {
		if !httpx.WriteBadRequest(w, r, err) {
			httpx.Internal(w, r, h.log, err)
		}
		return
	}

	v := httpx.Validate{}
	name := ""
	if body.Name == nil {
		v.Add("name", "informe o nome da lista", true)
	} else {
		name = strings.TrimSpace(*body.Name)
		v.Add("name", "informe o nome da lista", name == "")
		v.Add("name", "máximo de 120 caracteres", len([]rune(name)) > maxNameLen)
	}
	if err := v.Err(); err != nil {
		_ = httpx.WriteBadRequest(w, r, err)
		return
	}

	listID, err := uuid.NewV7()
	if err != nil {
		httpx.Internal(w, r, h.log, fmt.Errorf("new shopping list id: %w", err))
		return
	}

	list, err := h.q.CreateShoppingList(r.Context(), db.CreateShoppingListParams{
		ID:          listID,
		HouseholdID: id.HouseholdID,
		Name:        name,
		CreatedBy:   id.UserID,
	})
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, listView{
		ID:        list.ID.String(),
		Name:      list.Name,
		Status:    list.Status,
		CreatedBy: list.CreatedBy.String(),
		CreatedAt: formatTimeValue(list.CreatedAt),
	})
}

// Update renames a list and/or archives and reopens it.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	listID, ok := pathID(w, r)
	if !ok {
		return
	}

	base, err := h.q.GetShoppingList(r.Context(), db.GetShoppingListParams{
		HouseholdID: id.HouseholdID,
		ID:          listID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	var body listPayload
	if err := httpx.BindInto(w, r, &body); err != nil {
		if !httpx.WriteBadRequest(w, r, err) {
			httpx.Internal(w, r, h.log, err)
		}
		return
	}

	v := httpx.Validate{}
	name := base.Name
	if body.Name != nil {
		name = strings.TrimSpace(*body.Name)
		v.Add("name", "informe o nome da lista", name == "")
		v.Add("name", "máximo de 120 caracteres", len([]rune(name)) > maxNameLen)
	}

	status := base.Status
	if body.Status != nil {
		status = strings.TrimSpace(*body.Status)
		v.Add("status", "use open ou archived", !validStatus(status))
	}

	if err := v.Err(); err != nil {
		_ = httpx.WriteBadRequest(w, r, err)
		return
	}

	// Archive once, reopen clears the mark. Re-archiving keeps the original
	// timestamp so the archived view stays stable.
	archivedAt := base.ArchivedAt
	switch {
	case status == "archived" && archivedAt == nil:
		now := h.now().UTC()
		archivedAt = &now
	case status == "open":
		archivedAt = nil
	}

	rows, err := h.q.UpdateShoppingList(r.Context(), db.UpdateShoppingListParams{
		HouseholdID: id.HouseholdID,
		ID:          listID,
		Name:        name,
		Status:      status,
		ArchivedAt:  archivedAt,
	})
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}
	if rows == 0 {
		httpx.NotFound(w, r)
		return
	}

	updated, err := h.q.GetShoppingList(r.Context(), db.GetShoppingListParams{
		HouseholdID: id.HouseholdID,
		ID:          listID,
	})
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	view, err := h.view(r.Context(), updated)
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, view)
}

// Delete removes an empty list. A list with items must be archived instead.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	listID, ok := pathID(w, r)
	if !ok {
		return
	}

	if _, err := h.q.GetShoppingList(r.Context(), db.GetShoppingListParams{
		HouseholdID: id.HouseholdID,
		ID:          listID,
	}); errors.Is(err, pgx.ErrNoRows) {
		httpx.NotFound(w, r)
		return
	} else if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	count, err := h.q.CountShoppingItems(r.Context(), db.CountShoppingItemsParams{
		HouseholdID: id.HouseholdID,
		ListID:      listID,
	})
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}
	if count > 0 {
		httpx.Conflict(w, r, "a lista tem itens; arquive em vez de excluir")
		return
	}

	rows, err := h.q.DeleteShoppingList(r.Context(), db.DeleteShoppingListParams{
		HouseholdID: id.HouseholdID,
		ID:          listID,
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

// ListItems returns every item in a list, unchecked first.
func (h *Handler) ListItems(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	listID, ok := h.requireList(w, r, id)
	if !ok {
		return
	}

	rows, err := h.q.ListShoppingItems(r.Context(), db.ListShoppingItemsParams{
		HouseholdID: id.HouseholdID,
		ListID:      listID,
	})
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	items := make([]itemView, 0, len(rows))
	for _, row := range rows {
		items = append(items, itemRecordFromList(row).view())
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
}

// CreateItem appends an item to the end of a list.
func (h *Handler) CreateItem(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	listID, ok := h.requireList(w, r, id)
	if !ok {
		return
	}

	var body itemPayload
	if err := httpx.BindInto(w, r, &body); err != nil {
		if !httpx.WriteBadRequest(w, r, err) {
			httpx.Internal(w, r, h.log, err)
		}
		return
	}

	input, err := resolveItem(body, nil)
	if err != nil {
		if httpx.WriteBadRequest(w, r, err) {
			return
		}
		httpx.Internal(w, r, h.log, err)
		return
	}

	itemID, err := uuid.NewV7()
	if err != nil {
		httpx.Internal(w, r, h.log, fmt.Errorf("new shopping item id: %w", err))
		return
	}

	if _, err := h.q.CreateShoppingItem(r.Context(), db.CreateShoppingItemParams{
		ID:            itemID,
		HouseholdID:   id.HouseholdID,
		ListID:        listID,
		Name:          input.name,
		Quantity:      input.quantity,
		QuantityValue: input.quantityValue,
		Unit:          input.unit,
		Category:      input.category,
		CreatedBy:     id.UserID,
	}); err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	row, err := h.q.GetShoppingItem(r.Context(), db.GetShoppingItemParams{
		HouseholdID: id.HouseholdID,
		ID:          itemID,
	})
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, itemRecordFromGet(row).view())
}

// UpdateItem patches name, quantity, category or position.
func (h *Handler) UpdateItem(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	itemID, ok := pathID(w, r)
	if !ok {
		return
	}

	base, err := h.q.GetShoppingItem(r.Context(), db.GetShoppingItemParams{
		HouseholdID: id.HouseholdID,
		ID:          itemID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	var body itemPayload
	if err := httpx.BindInto(w, r, &body); err != nil {
		if !httpx.WriteBadRequest(w, r, err) {
			httpx.Internal(w, r, h.log, err)
		}
		return
	}

	record := itemRecordFromGet(base)
	input, err := resolveItem(body, &record)
	if err != nil {
		if httpx.WriteBadRequest(w, r, err) {
			return
		}
		httpx.Internal(w, r, h.log, err)
		return
	}

	rows, err := h.q.UpdateShoppingItem(r.Context(), db.UpdateShoppingItemParams{
		HouseholdID:   id.HouseholdID,
		ID:            itemID,
		Name:          input.name,
		Quantity:      input.quantity,
		QuantityValue: input.quantityValue,
		Unit:          input.unit,
		Category:      input.category,
		Position:      input.position,
	})
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}
	if rows == 0 {
		httpx.NotFound(w, r)
		return
	}

	row, err := h.q.GetShoppingItem(r.Context(), db.GetShoppingItemParams{
		HouseholdID: id.HouseholdID,
		ID:          itemID,
	})
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, itemRecordFromGet(row).view())
}

// DeleteItem removes an item from its list.
func (h *Handler) DeleteItem(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	itemID, ok := pathID(w, r)
	if !ok {
		return
	}

	rows, err := h.q.DeleteShoppingItem(r.Context(), db.DeleteShoppingItemParams{
		HouseholdID: id.HouseholdID,
		ID:          itemID,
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

// Check marks an item as bought. Repeating the call is a no-op that still
// returns 200 with the original checker and timestamp.
func (h *Handler) Check(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	itemID, ok := pathID(w, r)
	if !ok {
		return
	}

	base, err := h.q.GetShoppingItem(r.Context(), db.GetShoppingItemParams{
		HouseholdID: id.HouseholdID,
		ID:          itemID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	if base.CheckedAt == nil {
		now := h.now().UTC()
		checkedBy := id.UserID
		if _, err := h.q.CheckShoppingItem(r.Context(), db.CheckShoppingItemParams{
			HouseholdID: id.HouseholdID,
			ID:          itemID,
			CheckedBy:   &checkedBy,
			CheckedAt:   &now,
		}); err != nil {
			httpx.Internal(w, r, h.log, err)
			return
		}

		// A concurrent check may have won the conditional update; either way the
		// row now has exactly one checker.
		base, err = h.q.GetShoppingItem(r.Context(), db.GetShoppingItemParams{
			HouseholdID: id.HouseholdID,
			ID:          itemID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.NotFound(w, r)
			return
		}
		if err != nil {
			httpx.Internal(w, r, h.log, err)
			return
		}
	}

	httpx.WriteJSON(w, http.StatusOK, itemRecordFromGet(base).view())
}

// Uncheck clears the cart mark. Unchecking an unchecked item is a no-op.
func (h *Handler) Uncheck(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	itemID, ok := pathID(w, r)
	if !ok {
		return
	}

	rows, err := h.q.UncheckShoppingItem(r.Context(), db.UncheckShoppingItemParams{
		HouseholdID: id.HouseholdID,
		ID:          itemID,
	})
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}
	if rows == 0 {
		httpx.NotFound(w, r)
		return
	}

	row, err := h.q.GetShoppingItem(r.Context(), db.GetShoppingItemParams{
		HouseholdID: id.HouseholdID,
		ID:          itemID,
	})
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, itemRecordFromGet(row).view())
}

// ClearChecked discards every checked item, leaving the list ready to reuse.
func (h *Handler) ClearChecked(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	listID, ok := h.requireList(w, r, id)
	if !ok {
		return
	}

	if _, err := h.q.ClearCheckedShoppingItems(r.Context(), db.ClearCheckedShoppingItemsParams{
		HouseholdID: id.HouseholdID,
		ListID:      listID,
	}); err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type listPayload struct {
	Name   *string `json:"name"`
	Status *string `json:"status"`
}

type itemPayload struct {
	Name          *string  `json:"name"`
	Quantity      *string  `json:"quantity"`
	QuantityValue *float64 `json:"quantity_value"`
	Unit          *string  `json:"unit"`
	Category      *string  `json:"category"`
	Position      *int     `json:"position"`
}

type resolvedItem struct {
	name          string
	quantity      *string
	quantityValue *float64
	unit          *string
	category      *string
	position      int32
}

// resolveItem merges the payload over base (nil when creating) and validates
// every field, keyed by its JSON name (AGENTS.md R11).
func resolveItem(body itemPayload, base *itemRecord) (resolvedItem, error) {
	out := resolvedItem{}
	v := httpx.Validate{}

	switch {
	case body.Name != nil:
		out.name = strings.TrimSpace(*body.Name)
		v.Add("name", "informe o item", out.name == "")
		v.Add("name", "máximo de 120 caracteres", len([]rune(out.name)) > maxNameLen)
	case base != nil:
		out.name = base.Name
	default:
		v.Add("name", "informe o item", true)
	}

	if body.Quantity != nil {
		raw := strings.TrimSpace(*body.Quantity)
		if raw == "" {
			out.quantity = nil
		} else {
			out.quantity = &raw
			v.Add("quantity", "máximo de 40 caracteres", len([]rune(raw)) > maxQuantityLen)
		}
	} else if base != nil {
		out.quantity = base.Quantity
	}

	// Structured quantity (migration 0004). Zero clears both fields, which lets
	// the edit dialog remove the numeric amount without a second endpoint.
	cleared := body.QuantityValue != nil && *body.QuantityValue == 0
	if base != nil {
		out.quantityValue = base.QuantityValue
		out.unit = base.Unit
	}

	if body.QuantityValue != nil {
		value := *body.QuantityValue
		switch {
		case value == 0:
			out.quantityValue = nil
			out.unit = nil
		case value < 0:
			v.Add("quantity_value", "informe uma quantidade positiva", true)
		case value > 999_999_999.999:
			v.Add("quantity_value", "quantidade muito grande", true)
		default:
			out.quantityValue = &value
		}
	}

	if !cleared && body.Unit != nil {
		raw := strings.TrimSpace(*body.Unit)
		if raw == "" {
			unit := "un"
			out.unit = &unit
		} else {
			out.unit = &raw
			v.Add("unit", "unidade inválida", !validUnit(raw))
		}
	}

	if !cleared && out.quantityValue != nil && out.unit == nil {
		// A quantity always carries a unit; default to "un".
		unit := "un"
		out.unit = &unit
	}
	if !cleared && out.quantityValue == nil && body.Unit != nil && strings.TrimSpace(*body.Unit) != "" {
		v.Add("unit", "informe a quantidade antes da unidade", true)
	}
	if out.quantityValue == nil {
		out.unit = nil
	}

	if body.Category != nil {
		raw := strings.TrimSpace(*body.Category)
		if raw == "" {
			out.category = nil
		} else {
			out.category = &raw
			v.Add("category", "categoria inválida", !validCategory(raw))
		}
	} else if base != nil {
		out.category = base.Category
	}

	switch {
	case body.Position != nil:
		if *body.Position < 0 {
			v.Add("position", "posição inválida", true)
		} else {
			out.position = int32(*body.Position)
		}
	case base != nil:
		out.position = base.Position
	}

	if err := v.Err(); err != nil {
		return out, err
	}
	return out, nil
}

// requireList answers 404 when the list is missing or belongs to another
// household, so existence never leaks (AGENTS.md R1).
func (h *Handler) requireList(w http.ResponseWriter, r *http.Request, id identity.Identity) (uuid.UUID, bool) {
	listID, ok := pathID(w, r)
	if !ok {
		return uuid.Nil, false
	}

	if _, err := h.q.GetShoppingList(r.Context(), db.GetShoppingListParams{
		HouseholdID: id.HouseholdID,
		ID:          listID,
	}); errors.Is(err, pgx.ErrNoRows) {
		httpx.NotFound(w, r)
		return uuid.Nil, false
	} else if err != nil {
		httpx.Internal(w, r, h.log, err)
		return uuid.Nil, false
	}

	return listID, true
}

func (h *Handler) view(ctx context.Context, list db.ShoppingList) (listView, error) {
	stats, err := h.q.GetShoppingListStats(ctx, db.GetShoppingListStatsParams{
		HouseholdID: list.HouseholdID,
		ListID:      list.ID,
	})
	if err != nil {
		return listView{}, fmt.Errorf("shopping list stats: %w", err)
	}

	return listView{
		ID:           list.ID.String(),
		Name:         list.Name,
		Status:       list.Status,
		CreatedBy:    list.CreatedBy.String(),
		ArchivedAt:   formatTime(list.ArchivedAt),
		CreatedAt:    formatTimeValue(list.CreatedAt),
		ItemCount:    stats.ItemCount,
		CheckedCount: stats.CheckedCount,
	}, nil
}

type itemRecord struct {
	ID            uuid.UUID
	ListID        uuid.UUID
	Name          string
	Quantity      *string
	QuantityValue *float64
	Unit          *string
	Category      *string
	Position      int32
	CheckedBy     *uuid.UUID
	CheckedAt     *time.Time
	CreatedBy     uuid.UUID
	CreatedAt     time.Time
	CreatedByName *string
	CheckedByName *string
}

func itemRecordFromGet(row db.GetShoppingItemRow) itemRecord {
	return itemRecord{
		ID:            row.ID,
		ListID:        row.ListID,
		Name:          row.Name,
		Quantity:      row.Quantity,
		QuantityValue: row.QuantityValue,
		Unit:          row.Unit,
		Category:      row.Category,
		Position:      row.Position,
		CheckedBy:     row.CheckedBy,
		CheckedAt:     row.CheckedAt,
		CreatedBy:     row.CreatedBy,
		CreatedAt:     row.CreatedAt,
		CreatedByName: row.CreatedByName,
		CheckedByName: row.CheckedByName,
	}
}

func itemRecordFromList(row db.ListShoppingItemsRow) itemRecord {
	return itemRecord{
		ID:            row.ID,
		ListID:        row.ListID,
		Name:          row.Name,
		Quantity:      row.Quantity,
		QuantityValue: row.QuantityValue,
		Unit:          row.Unit,
		Category:      row.Category,
		Position:      row.Position,
		CheckedBy:     row.CheckedBy,
		CheckedAt:     row.CheckedAt,
		CreatedBy:     row.CreatedBy,
		CreatedAt:     row.CreatedAt,
		CreatedByName: row.CreatedByName,
		CheckedByName: row.CheckedByName,
	}
}

func (rec itemRecord) view() itemView {
	view := itemView{
		ID:            rec.ID.String(),
		ListID:        rec.ListID.String(),
		Name:          rec.Name,
		Quantity:      rec.Quantity,
		QuantityValue: rec.QuantityValue,
		Unit:          rec.Unit,
		Category:      rec.Category,
		Position:      rec.Position,
		Checked:       rec.CheckedAt != nil,
		CheckedAt:     formatTime(rec.CheckedAt),
		CreatedBy: memberRef{
			ID:          rec.CreatedBy.String(),
			DisplayName: deref(rec.CreatedByName),
		},
		CreatedAt: formatTimeValue(rec.CreatedAt),
	}

	if rec.CheckedBy != nil {
		view.CheckedBy = &memberRef{
			ID:          rec.CheckedBy.String(),
			DisplayName: deref(rec.CheckedByName),
		}
	}

	return view
}

func formatTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	value := t.UTC().Format(time.RFC3339)
	return &value
}

func formatTimeValue(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func validStatus(value string) bool {
	return value == "open" || value == "archived"
}

func validCategory(value string) bool {
	for _, category := range Categories {
		if category == value {
			return true
		}
	}
	return false
}

func validUnit(value string) bool {
	for _, unit := range Units {
		if unit == value {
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
