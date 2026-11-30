package inventory

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kraven_pedra/casa-rotinas/internal/db"
	"github.com/kraven_pedra/casa-rotinas/internal/httpx"
	"github.com/kraven_pedra/casa-rotinas/internal/identity"
	"github.com/kraven_pedra/casa-rotinas/internal/shopping"
)

// Locations is the closed set accepted by inventory_items.location.
var Locations = []string{"pantry", "fridge", "freezer", "other"}

const (
	maxNameLen     = 120
	maxNotesLen    = 2000
	maxNoteLen     = 200
	maxQuantity    = 999_999_999.999
	movementsLimit = 100
)

// Handler serves stock endpoints. It holds the pool because balance changes and
// their movement rows must commit together.
type Handler struct {
	q    *db.Queries
	pool *pgxpool.Pool
	log  *slog.Logger
	now  func() time.Time
}

// NewHandler wires the inventory HTTP layer. now may be nil outside tests.
func NewHandler(q *db.Queries, pool *pgxpool.Pool, log *slog.Logger, now func() time.Time) *Handler {
	if now == nil {
		now = time.Now
	}
	return &Handler{q: q, pool: pool, log: log, now: now}
}

type memberRef struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

type itemView struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Category    *string  `json:"category"`
	Quantity    float64  `json:"quantity"`
	Unit        string   `json:"unit"`
	Location    *string  `json:"location"`
	MinQuantity *float64 `json:"min_quantity"`
	Low         bool     `json:"low"`
	Notes       string   `json:"notes"`
	CreatedBy   string   `json:"created_by"`
	UpdatedBy   *string  `json:"updated_by"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

type movementView struct {
	ID              string    `json:"id"`
	InventoryItemID string    `json:"inventory_item_id"`
	Delta           float64   `json:"delta"`
	QuantityAfter   float64   `json:"quantity_after"`
	Reason          string    `json:"reason"`
	Note            string    `json:"note"`
	CreatedBy       memberRef `json:"created_by"`
	CreatedAt       string    `json:"created_at"`
}

// List returns the household's stock, optionally filtered. `low=true` keeps
// items at or below their minimum (zero included).
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())
	query := r.URL.Query()
	v := httpx.Validate{}

	params := db.ListInventoryItemsParams{HouseholdID: id.HouseholdID}

	if raw := strings.TrimSpace(query.Get("category")); raw != "" {
		if !validCategory(raw) {
			v.Add("category", "categoria inválida", true)
		} else {
			params.Category = &raw
		}
	}
	if raw := strings.TrimSpace(query.Get("location")); raw != "" {
		if !validLocation(raw) {
			v.Add("location", "local inválido", true)
		} else {
			params.Location = &raw
		}
	}
	if raw := strings.TrimSpace(query.Get("q")); raw != "" {
		if len([]rune(raw)) > 80 {
			v.Add("q", "busca muito longa", true)
		} else {
			search := "%" + raw + "%"
			params.Search = &search
		}
	}
	switch strings.TrimSpace(query.Get("low")) {
	case "", "false":
		params.LowOnly = false
	case "true":
		params.LowOnly = true
	default:
		v.Add("low", "use true ou false", true)
	}

	if err := v.Err(); err != nil {
		_ = httpx.WriteBadRequest(w, r, err)
		return
	}

	rows, err := h.q.ListInventoryItems(r.Context(), params)
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	items := make([]itemView, 0, len(rows))
	for _, row := range rows {
		items = append(items, itemViewFrom(row))
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
}

// Get returns one stock item.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	itemID, ok := pathID(w, r)
	if !ok {
		return
	}

	item, err := h.q.GetInventoryItem(r.Context(), db.GetInventoryItemParams{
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

	httpx.WriteJSON(w, http.StatusOK, itemViewFrom(item))
}

// Create adds a product to the stock and records the initial balance.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	var body createPayload
	if err := httpx.BindInto(w, r, &body); err != nil {
		if !httpx.WriteBadRequest(w, r, err) {
			httpx.Internal(w, r, h.log, err)
		}
		return
	}

	input, err := resolveCreate(body)
	if err != nil {
		if httpx.WriteBadRequest(w, r, err) {
			return
		}
		httpx.Internal(w, r, h.log, err)
		return
	}

	itemID, err := uuid.NewV7()
	if err != nil {
		httpx.Internal(w, r, h.log, fmt.Errorf("new inventory item id: %w", err))
		return
	}

	err = h.tx(r.Context(), func(q *db.Queries) error {
		item, err := q.CreateInventoryItem(r.Context(), db.CreateInventoryItemParams{
			ID:          itemID,
			HouseholdID: id.HouseholdID,
			Name:        input.name,
			Category:    input.category,
			Quantity:    input.quantity,
			Unit:        input.unit,
			Location:    input.location,
			MinQuantity: input.minQuantity,
			Notes:       input.notes,
			CreatedBy:   id.UserID,
		})
		if err != nil {
			return err
		}
		if item.Quantity > 0 {
			return h.recordMovement(r.Context(), q, id, item, item.Quantity, "initial", "")
		}
		return nil
	})
	if isUniqueViolation(err) {
		httpx.Conflict(w, r, "já existe um item com esse nome e unidade; ajuste a quantidade do item existente")
		return
	}
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	item, err := h.q.GetInventoryItem(r.Context(), db.GetInventoryItemParams{
		HouseholdID: id.HouseholdID,
		ID:          itemID,
	})
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, itemViewFrom(item))
}

// Update patches name, category, location, minimum or notes. Quantity changes go
// through consume/adjust so a movement is always recorded.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	itemID, ok := pathID(w, r)
	if !ok {
		return
	}

	base, err := h.q.GetInventoryItem(r.Context(), db.GetInventoryItemParams{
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

	var body updatePayload
	if err := httpx.BindInto(w, r, &body); err != nil {
		if !httpx.WriteBadRequest(w, r, err) {
			httpx.Internal(w, r, h.log, err)
		}
		return
	}

	input, err := resolveUpdate(body, base)
	if err != nil {
		if httpx.WriteBadRequest(w, r, err) {
			return
		}
		httpx.Internal(w, r, h.log, err)
		return
	}

	rows, err := h.q.UpdateInventoryItem(r.Context(), db.UpdateInventoryItemParams{
		HouseholdID: id.HouseholdID,
		ID:          itemID,
		Name:        input.name,
		Category:    input.category,
		Location:    input.location,
		MinQuantity: input.minQuantity,
		Notes:       input.notes,
		UpdatedBy:   &id.UserID,
	})
	if isUniqueViolation(err) {
		httpx.Conflict(w, r, "já existe um item com esse nome e unidade")
		return
	}
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}
	if rows == 0 {
		httpx.NotFound(w, r)
		return
	}

	item, err := h.q.GetInventoryItem(r.Context(), db.GetInventoryItemParams{
		HouseholdID: id.HouseholdID,
		ID:          itemID,
	})
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, itemViewFrom(item))
}

// Delete removes a stock item and its movement history.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	itemID, ok := pathID(w, r)
	if !ok {
		return
	}

	rows, err := h.q.DeleteInventoryItem(r.Context(), db.DeleteInventoryItemParams{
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

// Consume subtracts an amount and records who used it.
func (h *Handler) Consume(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	itemID, ok := pathID(w, r)
	if !ok {
		return
	}

	var body consumePayload
	if err := httpx.BindInto(w, r, &body); err != nil {
		if !httpx.WriteBadRequest(w, r, err) {
			httpx.Internal(w, r, h.log, err)
		}
		return
	}

	base, err := h.q.GetInventoryItem(r.Context(), db.GetInventoryItemParams{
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

	v := httpx.Validate{}
	amount := 0.0
	if body.Amount == nil {
		v.Add("amount", "informe a quantidade", true)
	} else {
		amount = *body.Amount
		v.Add("amount", "informe uma quantidade positiva", amount <= 0)
		v.Add("amount", "quantidade maior que o estoque", amount > base.Quantity)
		if amount > maxQuantity {
			v.Add("amount", "quantidade muito grande", true)
		}
	}
	note := trimNote(body.Note)
	v.Add("note", "máximo de 200 caracteres", len([]rune(note)) > maxNoteLen)
	if err := v.Err(); err != nil {
		_ = httpx.WriteBadRequest(w, r, err)
		return
	}

	after := round3(base.Quantity - amount)
	var updated db.InventoryItem
	err = h.tx(r.Context(), func(q *db.Queries) error {
		rows, err := q.SetInventoryQuantity(r.Context(), db.SetInventoryQuantityParams{
			HouseholdID: id.HouseholdID,
			ID:          itemID,
			Quantity:    after,
			UpdatedBy:   &id.UserID,
		})
		if err != nil {
			return err
		}
		if rows == 0 {
			return pgx.ErrNoRows
		}

		updated, err = q.GetInventoryItem(r.Context(), db.GetInventoryItemParams{
			HouseholdID: id.HouseholdID,
			ID:          itemID,
		})
		if err != nil {
			return err
		}

		return h.recordMovement(r.Context(), q, id, updated, -amount, "consume", note)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, itemViewFrom(updated))
}

// Adjust sets an absolute balance (stocktake) and records the difference.
func (h *Handler) Adjust(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	itemID, ok := pathID(w, r)
	if !ok {
		return
	}

	var body adjustPayload
	if err := httpx.BindInto(w, r, &body); err != nil {
		if !httpx.WriteBadRequest(w, r, err) {
			httpx.Internal(w, r, h.log, err)
		}
		return
	}

	base, err := h.q.GetInventoryItem(r.Context(), db.GetInventoryItemParams{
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

	v := httpx.Validate{}
	quantity := 0.0
	if body.Quantity == nil {
		v.Add("quantity", "informe a quantidade", true)
	} else {
		quantity = *body.Quantity
		v.Add("quantity", "informe uma quantidade maior ou igual a zero", quantity < 0)
		v.Add("quantity", "quantidade muito grande", quantity > maxQuantity)
	}
	note := trimNote(body.Note)
	v.Add("note", "máximo de 200 caracteres", len([]rune(note)) > maxNoteLen)
	if err := v.Err(); err != nil {
		_ = httpx.WriteBadRequest(w, r, err)
		return
	}

	quantity = round3(quantity)
	delta := round3(quantity - base.Quantity)
	var updated db.InventoryItem
	err = h.tx(r.Context(), func(q *db.Queries) error {
		rows, err := q.SetInventoryQuantity(r.Context(), db.SetInventoryQuantityParams{
			HouseholdID: id.HouseholdID,
			ID:          itemID,
			Quantity:    quantity,
			UpdatedBy:   &id.UserID,
		})
		if err != nil {
			return err
		}
		if rows == 0 {
			return pgx.ErrNoRows
		}

		updated, err = q.GetInventoryItem(r.Context(), db.GetInventoryItemParams{
			HouseholdID: id.HouseholdID,
			ID:          itemID,
		})
		if err != nil {
			return err
		}

		if delta == 0 {
			return nil
		}
		return h.recordMovement(r.Context(), q, id, updated, delta, "adjust", note)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, itemViewFrom(updated))
}

// Finish is the "acabou" action: zero the balance (recording the adjustment)
// and make sure the product is on the newest open shopping list.
func (h *Handler) Finish(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	itemID, ok := pathID(w, r)
	if !ok {
		return
	}

	base, err := h.q.GetInventoryItem(r.Context(), db.GetInventoryItemParams{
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

	var updated db.InventoryItem
	var listID uuid.UUID
	created := false

	err = h.tx(r.Context(), func(q *db.Queries) error {
		if base.Quantity > 0 {
			rows, err := q.SetInventoryQuantity(r.Context(), db.SetInventoryQuantityParams{
				HouseholdID: id.HouseholdID,
				ID:          itemID,
				Quantity:    0,
				UpdatedBy:   &id.UserID,
			})
			if err != nil {
				return err
			}
			if rows == 0 {
				return pgx.ErrNoRows
			}

			updated, err = q.GetInventoryItem(r.Context(), db.GetInventoryItemParams{
				HouseholdID: id.HouseholdID,
				ID:          itemID,
			})
			if err != nil {
				return err
			}
			if err := h.recordMovement(r.Context(), q, id, updated, -base.Quantity, "adjust", "acabou"); err != nil {
				return err
			}
		} else {
			updated = base
		}

		list, err := h.openList(r.Context(), q, id)
		if err != nil {
			return err
		}
		listID = list.ID

		if _, err := q.FindUncheckedShoppingItemByName(r.Context(), db.FindUncheckedShoppingItemByNameParams{
			HouseholdID: id.HouseholdID,
			ListID:      list.ID,
			Name:        base.Name,
		}); err == nil {
			return nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		shoppingItemID, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("new shopping item id: %w", err)
		}
		quantity := 1.0
		unit := base.Unit
		if _, err := q.CreateShoppingItem(r.Context(), db.CreateShoppingItemParams{
			ID:            shoppingItemID,
			HouseholdID:   id.HouseholdID,
			ListID:        list.ID,
			Name:          base.Name,
			QuantityValue: &quantity,
			Unit:          &unit,
			Category:      base.Category,
			CreatedBy:     id.UserID,
		}); err != nil {
			return err
		}

		created = true
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"item":                  itemViewFrom(updated),
		"list_id":               listID.String(),
		"shopping_item_created": created,
	})
}

// Movements returns the last 100 changes to an item, newest first.
func (h *Handler) Movements(w http.ResponseWriter, r *http.Request) {
	id := identity.MustFromContext(r.Context())

	itemID, ok := pathID(w, r)
	if !ok {
		return
	}

	if _, err := h.q.GetInventoryItem(r.Context(), db.GetInventoryItemParams{
		HouseholdID: id.HouseholdID,
		ID:          itemID,
	}); errors.Is(err, pgx.ErrNoRows) {
		httpx.NotFound(w, r)
		return
	} else if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	rows, err := h.q.ListInventoryMovements(r.Context(), db.ListInventoryMovementsParams{
		HouseholdID:     id.HouseholdID,
		InventoryItemID: itemID,
	})
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	items := make([]movementView, 0, len(rows))
	for _, row := range rows {
		items = append(items, movementView{
			ID:              row.ID.String(),
			InventoryItemID: row.InventoryItemID.String(),
			Delta:           row.Delta,
			QuantityAfter:   row.QuantityAfter,
			Reason:          row.Reason,
			Note:            row.Note,
			CreatedBy: memberRef{
				ID:          row.CreatedBy.String(),
				DisplayName: row.CreatedByName,
			},
			CreatedAt: formatTimeValue(row.CreatedAt),
		})
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
}

// Checkout turns the checked shopping items into stock and empties the cart.
func (h *Handler) Checkout(w http.ResponseWriter, r *http.Request) {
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

	stored := 0
	err := h.tx(r.Context(), func(q *db.Queries) error {
		checked, err := q.ListCheckedShoppingItems(r.Context(), db.ListCheckedShoppingItemsParams{
			HouseholdID: id.HouseholdID,
			ListID:      listID,
		})
		if err != nil {
			return err
		}

		for _, item := range checked {
			quantity := 1.0
			if item.QuantityValue != nil {
				quantity = *item.QuantityValue
			}
			unit := "un"
			if item.Unit != nil {
				unit = *item.Unit
			}

			purchaseID, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("new inventory item id: %w", err)
			}
			stock, err := q.UpsertInventoryPurchase(r.Context(), db.UpsertInventoryPurchaseParams{
				ID:          purchaseID,
				HouseholdID: id.HouseholdID,
				Name:        item.Name,
				Category:    item.Category,
				Quantity:    quantity,
				Unit:        unit,
				CreatedBy:   id.UserID,
			})
			if err != nil {
				return err
			}
			if err := h.recordMovement(r.Context(), q, id, stock, quantity, "purchase", ""); err != nil {
				return err
			}
		}

		if _, err := q.ClearCheckedShoppingItems(r.Context(), db.ClearCheckedShoppingItemsParams{
			HouseholdID: id.HouseholdID,
			ListID:      listID,
		}); err != nil {
			return err
		}

		stored = len(checked)
		return nil
	})
	if err != nil {
		httpx.Internal(w, r, h.log, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{"stored": stored})
}

type createPayload struct {
	Name        *string  `json:"name"`
	Category    *string  `json:"category"`
	Quantity    *float64 `json:"quantity"`
	Unit        *string  `json:"unit"`
	Location    *string  `json:"location"`
	MinQuantity *float64 `json:"min_quantity"`
	Notes       *string  `json:"notes"`
}

type updatePayload struct {
	Name        *string  `json:"name"`
	Category    *string  `json:"category"`
	Location    *string  `json:"location"`
	MinQuantity *float64 `json:"min_quantity"`
	Notes       *string  `json:"notes"`
}

type consumePayload struct {
	Amount *float64 `json:"amount"`
	Note   *string  `json:"note"`
}

type adjustPayload struct {
	Quantity *float64 `json:"quantity"`
	Note     *string  `json:"note"`
}

type resolvedCreate struct {
	name        string
	category    *string
	quantity    float64
	unit        string
	location    *string
	minQuantity *float64
	notes       string
}

func resolveCreate(body createPayload) (resolvedCreate, error) {
	out := resolvedCreate{}
	v := httpx.Validate{}

	if body.Name == nil {
		v.Add("name", "informe o nome do item", true)
	} else {
		out.name = strings.TrimSpace(*body.Name)
		v.Add("name", "informe o nome do item", out.name == "")
		v.Add("name", "máximo de 120 caracteres", len([]rune(out.name)) > maxNameLen)
	}

	out.category = optionalCategory(body.Category, v)
	out.location = optionalLocation(body.Location, v)

	if body.Quantity != nil {
		out.quantity = *body.Quantity
		v.Add("quantity", "quantidade inválida", out.quantity < 0)
		v.Add("quantity", "quantidade muito grande", out.quantity > maxQuantity)
	}
	out.quantity = round3(out.quantity)

	if body.Unit != nil {
		raw := strings.TrimSpace(*body.Unit)
		if raw == "" {
			out.unit = "un"
		} else {
			out.unit = raw
			v.Add("unit", "unidade inválida", !validUnit(raw))
		}
	} else {
		out.unit = "un"
	}

	if body.MinQuantity != nil {
		value := round3(*body.MinQuantity)
		v.Add("min_quantity", "quantidade inválida", value < 0)
		v.Add("min_quantity", "quantidade muito grande", value > maxQuantity)
		if value > 0 {
			out.minQuantity = &value
		} else {
			out.minQuantity = nil
		}
	}

	out.notes = optionalNotes(body.Notes, v)

	if err := v.Err(); err != nil {
		return out, err
	}
	return out, nil
}

func resolveUpdate(body updatePayload, base db.InventoryItem) (resolvedCreate, error) {
	out := resolvedCreate{
		name:        base.Name,
		category:    base.Category,
		quantity:    base.Quantity,
		unit:        base.Unit,
		location:    base.Location,
		minQuantity: base.MinQuantity,
		notes:       base.Notes,
	}
	v := httpx.Validate{}

	if body.Name != nil {
		out.name = strings.TrimSpace(*body.Name)
		v.Add("name", "informe o nome do item", out.name == "")
		v.Add("name", "máximo de 120 caracteres", len([]rune(out.name)) > maxNameLen)
	}

	if body.Category != nil {
		out.category = optionalCategory(body.Category, v)
	}
	if body.Location != nil {
		out.location = optionalLocation(body.Location, v)
	}

	if body.MinQuantity != nil {
		value := round3(*body.MinQuantity)
		v.Add("min_quantity", "quantidade inválida", value < 0)
		v.Add("min_quantity", "quantidade muito grande", value > maxQuantity)
		if value > 0 {
			out.minQuantity = &value
		} else {
			out.minQuantity = nil
		}
	}

	if body.Notes != nil {
		out.notes = optionalNotes(body.Notes, v)
	}

	if err := v.Err(); err != nil {
		return out, err
	}
	return out, nil
}

// optionalName is gone; resolveCreate validates the required name inline.
func optionalCategory(value *string, v httpx.Validate) *string {
	if value == nil {
		return nil
	}
	raw := strings.TrimSpace(*value)
	if raw == "" {
		return nil
	}
	v.Add("category", "categoria inválida", !validCategory(raw))
	return &raw
}

func optionalLocation(value *string, v httpx.Validate) *string {
	if value == nil {
		return nil
	}
	raw := strings.TrimSpace(*value)
	if raw == "" {
		return nil
	}
	v.Add("location", "local inválido", !validLocation(raw))
	return &raw
}

func optionalNotes(value *string, v httpx.Validate) string {
	if value == nil {
		return ""
	}
	notes := strings.TrimSpace(*value)
	v.Add("notes", "máximo de 2000 caracteres", len([]rune(notes)) > maxNotesLen)
	return notes
}

func trimNote(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func (h *Handler) recordMovement(
	ctx context.Context,
	q *db.Queries,
	id identity.Identity,
	item db.InventoryItem,
	delta float64,
	reason string,
	note string,
) error {
	movementID, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("new movement id: %w", err)
	}

	_, err = q.InsertInventoryMovement(ctx, db.InsertInventoryMovementParams{
		ID:              movementID,
		HouseholdID:     id.HouseholdID,
		InventoryItemID: item.ID,
		Delta:           round3(delta),
		QuantityAfter:   round3(item.Quantity),
		Reason:          reason,
		Note:            note,
		CreatedBy:       id.UserID,
	})
	if err != nil {
		return fmt.Errorf("record inventory movement: %w", err)
	}
	return nil
}

// openList returns the newest open shopping list, creating "Compras" when there
// is none.
func (h *Handler) openList(ctx context.Context, q *db.Queries, id identity.Identity) (db.ShoppingList, error) {
	status := "open"
	lists, err := q.ListShoppingLists(ctx, db.ListShoppingListsParams{
		HouseholdID: id.HouseholdID,
		Status:      &status,
	})
	if err != nil {
		return db.ShoppingList{}, err
	}
	if len(lists) > 0 {
		return q.GetShoppingList(ctx, db.GetShoppingListParams{
			HouseholdID: id.HouseholdID,
			ID:          lists[0].ID,
		})
	}

	listID, err := uuid.NewV7()
	if err != nil {
		return db.ShoppingList{}, fmt.Errorf("new shopping list id: %w", err)
	}
	return q.CreateShoppingList(ctx, db.CreateShoppingListParams{
		ID:          listID,
		HouseholdID: id.HouseholdID,
		Name:        "Compras",
		CreatedBy:   id.UserID,
	})
}

func (h *Handler) tx(ctx context.Context, fn func(*db.Queries) error) error {
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin inventory transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := fn(h.q.WithTx(tx)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit inventory transaction: %w", err)
	}
	return nil
}

func itemViewFrom(item db.InventoryItem) itemView {
	view := itemView{
		ID:          item.ID.String(),
		Name:        item.Name,
		Category:    item.Category,
		Quantity:    item.Quantity,
		Unit:        item.Unit,
		Location:    item.Location,
		MinQuantity: item.MinQuantity,
		Low:         item.Quantity == 0 || (item.MinQuantity != nil && item.Quantity <= *item.MinQuantity),
		Notes:       item.Notes,
		CreatedBy:   item.CreatedBy.String(),
		CreatedAt:   formatTimeValue(item.CreatedAt),
		UpdatedAt:   formatTimeValue(item.UpdatedAt),
	}
	if item.UpdatedBy != nil {
		value := item.UpdatedBy.String()
		view.UpdatedBy = &value
	}
	return view
}

func round3(value float64) float64 {
	return math.Round(value*1000) / 1000
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func validCategory(value string) bool {
	for _, category := range shopping.Categories {
		if category == value {
			return true
		}
	}
	return false
}

func validUnit(value string) bool {
	for _, unit := range shopping.Units {
		if unit == value {
			return true
		}
	}
	return false
}

func validLocation(value string) bool {
	for _, location := range Locations {
		if location == value {
			return true
		}
	}
	return false
}

func formatTimeValue(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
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
