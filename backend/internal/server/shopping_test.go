package server_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type shoppingListJSON struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Status       string  `json:"status"`
	CreatedBy    string  `json:"created_by"`
	ArchivedAt   *string `json:"archived_at"`
	CreatedAt    string  `json:"created_at"`
	ItemCount    int     `json:"item_count"`
	CheckedCount int     `json:"checked_count"`
}

type shoppingListListJSON struct {
	Items      []shoppingListJSON `json:"items"`
	NextCursor *string            `json:"next_cursor"`
}

type shoppingItemJSON struct {
	ID            string        `json:"id"`
	ListID        string        `json:"list_id"`
	Name          string        `json:"name"`
	Quantity      *string       `json:"quantity"`
	QuantityValue *float64      `json:"quantity_value"`
	Unit          *string       `json:"unit"`
	Category      *string       `json:"category"`
	Position      int           `json:"position"`
	Checked       bool          `json:"checked"`
	CheckedBy     *assigneeJSON `json:"checked_by"`
	CheckedAt     *string       `json:"checked_at"`
	CreatedBy     assigneeJSON  `json:"created_by"`
	CreatedAt     string        `json:"created_at"`
}

type shoppingItemListJSON struct {
	Items      []shoppingItemJSON `json:"items"`
	NextCursor *string            `json:"next_cursor"`
}

func createShoppingList(t *testing.T, h http.Handler, cookie *http.Cookie, body map[string]any) shoppingListJSON {
	t.Helper()
	rec := call(t, h, http.MethodPost, "/api/v1/shopping-lists", body, cookie, true)
	mustStatus(t, rec, http.StatusCreated)
	return decode[shoppingListJSON](t, rec)
}

func createShoppingItem(t *testing.T, h http.Handler, cookie *http.Cookie, listID string, body map[string]any) shoppingItemJSON {
	t.Helper()
	rec := call(t, h, http.MethodPost, "/api/v1/shopping-lists/"+listID+"/items", body, cookie, true)
	mustStatus(t, rec, http.StatusCreated)
	return decode[shoppingItemJSON](t, rec)
}

func listShoppingItems(t *testing.T, h http.Handler, cookie *http.Cookie, listID string) shoppingItemListJSON {
	t.Helper()
	rec := call(t, h, http.MethodGet, "/api/v1/shopping-lists/"+listID+"/items", nil, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	return decode[shoppingItemListJSON](t, rec)
}

func TestShoppingListLifecycle(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	list := createShoppingList(t, h, cookie, map[string]any{"name": "Mercado"})
	if list.Status != "open" || list.Name != "Mercado" {
		t.Fatalf("unexpected list: %#v", list)
	}
	if list.ItemCount != 0 || list.CheckedCount != 0 {
		t.Fatalf("counts = %d/%d, want 0/0", list.CheckedCount, list.ItemCount)
	}
	if list.ArchivedAt != nil {
		t.Fatalf("archived_at = %v, want null", *list.ArchivedAt)
	}

	rec := call(t, h, http.MethodGet, "/api/v1/shopping-lists/"+list.ID, nil, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	if got := decode[shoppingListJSON](t, rec); got.ID != list.ID {
		t.Fatalf("get returned %q", got.ID)
	}

	rec = call(t, h, http.MethodGet, "/api/v1/shopping-lists", nil, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	open := decode[shoppingListListJSON](t, rec)
	if len(open.Items) != 1 || open.Items[0].ID != list.ID || open.NextCursor != nil {
		t.Fatalf("unexpected open list: %#v", open)
	}

	// Archive and rename in one patch.
	rec = call(t, h, http.MethodPatch, "/api/v1/shopping-lists/"+list.ID, map[string]any{
		"name":   "Mercado da semana",
		"status": "archived",
	}, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	archived := decode[shoppingListJSON](t, rec)
	if archived.Status != "archived" || archived.Name != "Mercado da semana" {
		t.Fatalf("unexpected archived list: %#v", archived)
	}
	if archived.ArchivedAt == nil {
		t.Fatal("archived_at was not set")
	}
	archivedAt := *archived.ArchivedAt

	// Re-archiving keeps the original timestamp.
	rec = call(t, h, http.MethodPatch, "/api/v1/shopping-lists/"+list.ID,
		map[string]any{"status": "archived"}, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	if got := decode[shoppingListJSON](t, rec); got.ArchivedAt == nil || *got.ArchivedAt != archivedAt {
		t.Fatalf("archived_at changed on re-archive: %v", got.ArchivedAt)
	}

	archivedList := decode[shoppingListListJSON](t,
		call(t, h, http.MethodGet, "/api/v1/shopping-lists?status=archived", nil, cookie, true))
	if len(archivedList.Items) != 1 || archivedList.Items[0].ID != list.ID {
		t.Fatalf("unexpected archived list: %#v", archivedList.Items)
	}
	openList := decode[shoppingListListJSON](t,
		call(t, h, http.MethodGet, "/api/v1/shopping-lists?status=open", nil, cookie, true))
	if len(openList.Items) != 0 {
		t.Fatalf("archived list still open: %#v", openList.Items)
	}
	all := decode[shoppingListListJSON](t,
		call(t, h, http.MethodGet, "/api/v1/shopping-lists?status=all", nil, cookie, true))
	if len(all.Items) != 1 {
		t.Fatalf("status=all returned %d lists", len(all.Items))
	}

	// Reopen.
	rec = call(t, h, http.MethodPatch, "/api/v1/shopping-lists/"+list.ID,
		map[string]any{"status": "open"}, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	if got := decode[shoppingListJSON](t, rec); got.Status != "open" || got.ArchivedAt != nil {
		t.Fatalf("reopen did not clear archived_at: %#v", got)
	}

	rec = call(t, h, http.MethodDelete, "/api/v1/shopping-lists/"+list.ID, nil, cookie, true)
	mustStatus(t, rec, http.StatusNoContent)

	for _, method := range []string{http.MethodGet, http.MethodPatch, http.MethodDelete} {
		rec = call(t, h, method, "/api/v1/shopping-lists/"+list.ID, map[string]any{"name": "X"}, cookie, true)
		mustStatus(t, rec, http.StatusNotFound)
	}
}

func TestShoppingListDefaultsToMostRecentOpen(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	first := createShoppingList(t, h, cookie, map[string]any{"name": "Primeira"})
	second := createShoppingList(t, h, cookie, map[string]any{"name": "Segunda"})

	// Reopen the first one so it is not the newest by status.
	rec := call(t, h, http.MethodGet, "/api/v1/shopping-lists", nil, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	open := decode[shoppingListListJSON](t, rec)
	if len(open.Items) != 2 {
		t.Fatalf("open lists = %d, want 2", len(open.Items))
	}
	if open.Items[0].ID != second.ID || open.Items[1].ID != first.ID {
		t.Fatalf("open lists are not newest first: %#v", open.Items)
	}
}

func TestShoppingListValidation(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	cases := []struct {
		name  string
		body  map[string]any
		field string
	}{
		{"missing name", map[string]any{}, "name"},
		{"blank name", map[string]any{"name": "   "}, "name"},
		{"long name", map[string]any{"name": strings.Repeat("a", 121)}, "name"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := call(t, h, http.MethodPost, "/api/v1/shopping-lists", tc.body, cookie, true)
			mustStatus(t, rec, http.StatusBadRequest)
			if problem := decode[problemJSON](t, rec); problem.Errors[tc.field] == "" {
				t.Fatalf("errors[%q] missing: %#v", tc.field, problem.Errors)
			}
		})
	}

	rec := call(t, h, http.MethodPost, "/api/v1/shopping-lists",
		map[string]any{"name": "X", "bogus": true}, cookie, true)
	mustStatus(t, rec, http.StatusBadRequest)

	rec = call(t, h, http.MethodGet, "/api/v1/shopping-lists?status=maybe", nil, cookie, true)
	mustStatus(t, rec, http.StatusBadRequest)

	list := createShoppingList(t, h, cookie, map[string]any{"name": "X"})
	rec = call(t, h, http.MethodPatch, "/api/v1/shopping-lists/"+list.ID,
		map[string]any{"status": "closed"}, cookie, true)
	mustStatus(t, rec, http.StatusBadRequest)

	rec = call(t, h, http.MethodPatch, "/api/v1/shopping-lists/"+list.ID,
		map[string]any{"name": " "}, cookie, true)
	mustStatus(t, rec, http.StatusBadRequest)
}

func TestDeleteShoppingListWithItemsConflicts(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	list := createShoppingList(t, h, cookie, map[string]any{"name": "Mercado"})
	item := createShoppingItem(t, h, cookie, list.ID, map[string]any{"name": "Leite"})

	rec := call(t, h, http.MethodDelete, "/api/v1/shopping-lists/"+list.ID, nil, cookie, true)
	mustStatus(t, rec, http.StatusConflict)
	if !strings.Contains(strings.ToLower(rec.Body.String()), "arquive") {
		t.Fatalf("conflict detail does not hint at archiving: %s", rec.Body.String())
	}

	rec = call(t, h, http.MethodDelete, "/api/v1/items/"+item.ID, nil, cookie, true)
	mustStatus(t, rec, http.StatusNoContent)

	rec = call(t, h, http.MethodDelete, "/api/v1/shopping-lists/"+list.ID, nil, cookie, true)
	mustStatus(t, rec, http.StatusNoContent)
}

func TestShoppingItemsCRUDAndPositions(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	list := createShoppingList(t, h, cookie, map[string]any{"name": "Mercado"})

	first := createShoppingItem(t, h, cookie, list.ID, map[string]any{
		"name":     "Banana",
		"quantity": "6",
		"category": "hortifruti",
	})
	second := createShoppingItem(t, h, cookie, list.ID, map[string]any{"name": "Pão", "category": "padaria"})
	third := createShoppingItem(t, h, cookie, list.ID, map[string]any{"name": "Sabão"})

	if first.Position != 0 || second.Position != 1 || third.Position != 2 {
		t.Fatalf("positions = %d,%d,%d; want 0,1,2", first.Position, second.Position, third.Position)
	}
	if first.Quantity == nil || *first.Quantity != "6" || first.Category == nil || *first.Category != "hortifruti" {
		t.Fatalf("quantity/category not persisted: %#v", first)
	}
	if first.Checked || first.CheckedBy != nil || first.CheckedAt != nil {
		t.Fatalf("new item is already checked: %#v", first)
	}
	if first.CreatedBy.DisplayName != "Ana" {
		t.Fatalf("created_by = %#v", first.CreatedBy)
	}

	items := listShoppingItems(t, h, cookie, list.ID)
	if len(items.Items) != 3 || items.Items[0].ID != first.ID || items.Items[2].ID != third.ID {
		t.Fatalf("unexpected item order: %#v", items.Items)
	}
	if items.NextCursor != nil {
		t.Fatalf("next_cursor = %v, want null", *items.NextCursor)
	}

	rec := call(t, h, http.MethodPatch, "/api/v1/items/"+second.ID, map[string]any{
		"name":     "Pão francês",
		"quantity": "1 kg",
		"category": "",
		"position": 5,
	}, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	updated := decode[shoppingItemJSON](t, rec)
	if updated.Name != "Pão francês" || updated.Quantity == nil || *updated.Quantity != "1 kg" {
		t.Fatalf("unexpected updated item: %#v", updated)
	}
	if updated.Category != nil {
		t.Fatalf("empty category was not cleared: %v", *updated.Category)
	}
	if updated.Position != 5 {
		t.Fatalf("position = %d, want 5", updated.Position)
	}

	// Validation.
	for _, tc := range []struct {
		name  string
		body  map[string]any
		field string
	}{
		{"missing name", map[string]any{}, "name"},
		{"bad category", map[string]any{"name": "X", "category": "brinquedos"}, "category"},
		{"long quantity", map[string]any{"name": "X", "quantity": strings.Repeat("a", 41)}, "quantity"},
		{"negative position", map[string]any{"name": "X", "position": -1}, "position"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := call(t, h, http.MethodPost, "/api/v1/shopping-lists/"+list.ID+"/items", tc.body, cookie, true)
			mustStatus(t, rec, http.StatusBadRequest)
			if problem := decode[problemJSON](t, rec); problem.Errors[tc.field] == "" {
				t.Fatalf("errors[%q] missing: %#v", tc.field, problem.Errors)
			}
		})
	}

	rec = call(t, h, http.MethodPost, "/api/v1/shopping-lists/"+list.ID+"/items",
		map[string]any{"name": "X", "bogus": true}, cookie, true)
	mustStatus(t, rec, http.StatusBadRequest)

	rec = call(t, h, http.MethodDelete, "/api/v1/items/"+third.ID, nil, cookie, true)
	mustStatus(t, rec, http.StatusNoContent)
	rec = call(t, h, http.MethodDelete, "/api/v1/items/"+third.ID, nil, cookie, true)
	mustStatus(t, rec, http.StatusNotFound)

	for _, path := range []string{
		"/api/v1/shopping-lists/" + uuid.Must(uuid.NewV7()).String() + "/items",
	} {
		rec := call(t, h, http.MethodGet, path, nil, cookie, true)
		mustStatus(t, rec, http.StatusNotFound)
	}

	rec = call(t, h, http.MethodPost, "/api/v1/shopping-lists/"+uuid.Must(uuid.NewV7()).String()+"/items",
		map[string]any{"name": "X"}, cookie, true)
	mustStatus(t, rec, http.StatusNotFound)

	rec = call(t, h, http.MethodPatch, "/api/v1/items/"+uuid.Must(uuid.NewV7()).String(),
		map[string]any{"name": "X"}, cookie, true)
	mustStatus(t, rec, http.StatusNotFound)

	rec = call(t, h, http.MethodPost, "/api/v1/items/not-a-uuid/check", nil, cookie, true)
	mustStatus(t, rec, http.StatusNotFound)
}

func TestCheckIsIdempotent(t *testing.T) {
	h := newHandler(t)
	owner := setupOwner(t, h)
	member := joinHousehold(t, h, owner, "bia@example.com", "Bia")

	list := createShoppingList(t, h, owner, map[string]any{"name": "Mercado"})
	item := createShoppingItem(t, h, owner, list.ID, map[string]any{"name": "Leite"})

	rec := call(t, h, http.MethodPost, "/api/v1/items/"+item.ID+"/check", nil, owner, true)
	mustStatus(t, rec, http.StatusOK)
	checked := decode[shoppingItemJSON](t, rec)
	if !checked.Checked || checked.CheckedBy == nil || checked.CheckedBy.DisplayName != "Ana" {
		t.Fatalf("unexpected checked item: %#v", checked)
	}
	if checked.CheckedAt == nil || *checked.CheckedAt != "2026-11-30T15:00:00Z" {
		t.Fatalf("checked_at = %v", checked.CheckedAt)
	}
	checkedAt := *checked.CheckedAt

	// A second member checking it again must not steal the credit.
	rec = call(t, h, http.MethodPost, "/api/v1/items/"+item.ID+"/check", nil, member, true)
	mustStatus(t, rec, http.StatusOK)
	again := decode[shoppingItemJSON](t, rec)
	if again.CheckedAt == nil || *again.CheckedAt != checkedAt {
		t.Fatalf("checked_at changed on second check: %v", again.CheckedAt)
	}
	if again.CheckedBy == nil || again.CheckedBy.DisplayName != "Ana" {
		t.Fatalf("checked_by changed on second check: %#v", again.CheckedBy)
	}

	// Uncheck is idempotent too.
	rec = call(t, h, http.MethodPost, "/api/v1/items/"+item.ID+"/uncheck", nil, member, true)
	mustStatus(t, rec, http.StatusOK)
	unchecked := decode[shoppingItemJSON](t, rec)
	if unchecked.Checked || unchecked.CheckedBy != nil || unchecked.CheckedAt != nil {
		t.Fatalf("uncheck did not clear the item: %#v", unchecked)
	}
	rec = call(t, h, http.MethodPost, "/api/v1/items/"+item.ID+"/uncheck", nil, member, true)
	mustStatus(t, rec, http.StatusOK)

	// clear-checked removes only the marked ones.
	keep := createShoppingItem(t, h, owner, list.ID, map[string]any{"name": "Arroz"})
	gone := createShoppingItem(t, h, owner, list.ID, map[string]any{"name": "Feijão"})
	rec = call(t, h, http.MethodPost, "/api/v1/items/"+gone.ID+"/check", nil, owner, true)
	mustStatus(t, rec, http.StatusOK)

	rec = call(t, h, http.MethodPost, "/api/v1/shopping-lists/"+list.ID+"/clear-checked", nil, owner, true)
	mustStatus(t, rec, http.StatusNoContent)

	remaining := listShoppingItems(t, h, owner, list.ID)
	if len(remaining.Items) != 2 {
		t.Fatalf("clear-checked left %d items", len(remaining.Items))
	}
	for _, it := range remaining.Items {
		if it.ID == gone.ID {
			t.Fatalf("checked item %q was not removed", gone.Name)
		}
	}
	if remaining.Items[0].ID != item.ID || remaining.Items[1].ID != keep.ID {
		t.Fatalf("unexpected remaining items: %#v", remaining.Items)
	}

	// The list counters reflect the current state.
	rec = call(t, h, http.MethodGet, "/api/v1/shopping-lists/"+list.ID, nil, owner, true)
	mustStatus(t, rec, http.StatusOK)
	view := decode[shoppingListJSON](t, rec)
	if view.ItemCount != 2 || view.CheckedCount != 0 {
		t.Fatalf("counts = %d/%d, want 0/2", view.CheckedCount, view.ItemCount)
	}
}

func TestShoppingIsScopedToHousehold(t *testing.T) {
	h, pool := newHandlerWithPool(t)
	owner := setupOwner(t, h)

	list := createShoppingList(t, h, owner, map[string]any{"name": "Segredo"})
	item := createShoppingItem(t, h, owner, list.ID, map[string]any{"name": "Café"})

	seedHouseholdUser(t, pool, "outra@example.com")
	other := loginAs(t, h, "outra@example.com", "senha-forte-123")

	lists := decode[shoppingListListJSON](t,
		call(t, h, http.MethodGet, "/api/v1/shopping-lists?status=all", nil, other, true))
	if len(lists.Items) != 0 {
		t.Fatalf("other household sees lists: %#v", lists.Items)
	}

	for _, req := range []struct {
		method string
		path   string
		body   map[string]any
	}{
		{http.MethodGet, "/api/v1/shopping-lists/" + list.ID, nil},
		{http.MethodPatch, "/api/v1/shopping-lists/" + list.ID, map[string]any{"name": "Invadida"}},
		{http.MethodDelete, "/api/v1/shopping-lists/" + list.ID, nil},
		{http.MethodGet, "/api/v1/shopping-lists/" + list.ID + "/items", nil},
		{http.MethodPost, "/api/v1/shopping-lists/" + list.ID + "/items", map[string]any{"name": "X"}},
		{http.MethodPost, "/api/v1/shopping-lists/" + list.ID + "/clear-checked", nil},
		{http.MethodPatch, "/api/v1/items/" + item.ID, map[string]any{"name": "X"}},
		{http.MethodDelete, "/api/v1/items/" + item.ID, nil},
		{http.MethodPost, "/api/v1/items/" + item.ID + "/check", nil},
		{http.MethodPost, "/api/v1/items/" + item.ID + "/uncheck", nil},
	} {
		rec := call(t, h, req.method, req.path, req.body, other, true)
		mustStatus(t, rec, http.StatusNotFound)
	}

	// The owner's data is untouched.
	got := decode[shoppingItemListJSON](t,
		call(t, h, http.MethodGet, "/api/v1/shopping-lists/"+list.ID+"/items", nil, owner, true)).Items
	if len(got) != 1 || got[0].Name != "Café" || got[0].Checked {
		t.Fatalf("owner data was modified: %#v", got)
	}
}

func TestBothMembersShareTheShoppingList(t *testing.T) {
	h := newHandler(t)
	owner := setupOwner(t, h)
	member := joinHousehold(t, h, owner, "bia@example.com", "Bia")

	list := createShoppingList(t, h, owner, map[string]any{"name": "Mercado"})
	item := createShoppingItem(t, h, owner, list.ID, map[string]any{"name": "Leite"})

	seen := listShoppingItems(t, h, member, list.ID)
	if len(seen.Items) != 1 || seen.Items[0].ID != item.ID {
		t.Fatalf("member does not see the owner's item: %#v", seen.Items)
	}
	if seen.Items[0].CreatedBy.DisplayName != "Ana" {
		t.Fatalf("member sees created_by = %#v", seen.Items[0].CreatedBy)
	}

	rec := call(t, h, http.MethodPost, "/api/v1/items/"+item.ID+"/check", nil, member, true)
	mustStatus(t, rec, http.StatusOK)

	// The owner sees who actually checked it.
	rec = call(t, h, http.MethodGet, "/api/v1/shopping-lists/"+list.ID+"/items", nil, owner, true)
	mustStatus(t, rec, http.StatusOK)
	ownerView := decode[shoppingItemListJSON](t, rec)
	if len(ownerView.Items) != 1 || !ownerView.Items[0].Checked {
		t.Fatalf("owner does not see the check: %#v", ownerView.Items)
	}
	if ownerView.Items[0].CheckedBy == nil || ownerView.Items[0].CheckedBy.DisplayName != "Bia" {
		t.Fatalf("owner sees checked_by = %#v", ownerView.Items[0].CheckedBy)
	}

	// Adding from the member is visible to the owner too.
	added := createShoppingItem(t, h, member, list.ID, map[string]any{"name": "Pão"})
	rec = call(t, h, http.MethodGet, "/api/v1/shopping-lists/"+list.ID+"/items", nil, owner, true)
	mustStatus(t, rec, http.StatusOK)
	got := decode[shoppingItemListJSON](t, rec)
	if len(got.Items) != 2 || got.Items[0].ID != added.ID {
		t.Fatalf("owner does not see the member's item: %#v", got.Items)
	}
}

func TestShoppingRequiresAuthentication(t *testing.T) {
	h := newHandler(t)
	listID := uuid.Must(uuid.NewV7()).String()
	itemID := uuid.Must(uuid.NewV7()).String()

	for _, path := range []string{
		"/api/v1/shopping-lists",
		"/api/v1/shopping-lists/" + listID,
		"/api/v1/shopping-lists/" + listID + "/items",
	} {
		rec := call(t, h, http.MethodGet, path, nil, nil, true)
		mustStatus(t, rec, http.StatusUnauthorized)
	}

	rec := call(t, h, http.MethodPost, "/api/v1/items/"+itemID+"/check", nil, nil, true)
	mustStatus(t, rec, http.StatusUnauthorized)

	rec = call(t, h, http.MethodPost, "/api/v1/shopping-lists", map[string]any{"name": "X"}, nil, true)
	mustStatus(t, rec, http.StatusUnauthorized)
}
