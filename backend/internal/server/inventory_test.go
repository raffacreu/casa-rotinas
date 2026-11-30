package server_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type inventoryItemJSON struct {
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

type inventoryListJSON struct {
	Items      []inventoryItemJSON `json:"items"`
	NextCursor *string             `json:"next_cursor"`
}

type inventoryMovementJSON struct {
	ID              string       `json:"id"`
	InventoryItemID string       `json:"inventory_item_id"`
	Delta           float64      `json:"delta"`
	QuantityAfter   float64      `json:"quantity_after"`
	Reason          string       `json:"reason"`
	Note            string       `json:"note"`
	CreatedBy       assigneeJSON `json:"created_by"`
	CreatedAt       string       `json:"created_at"`
}

type inventoryMovementListJSON struct {
	Items      []inventoryMovementJSON `json:"items"`
	NextCursor *string                 `json:"next_cursor"`
}

type finishJSON struct {
	Item                inventoryItemJSON `json:"item"`
	ListID              string            `json:"list_id"`
	ShoppingItemCreated bool              `json:"shopping_item_created"`
}

type checkoutJSON struct {
	Stored int `json:"stored"`
}

func createInventoryItem(t *testing.T, h http.Handler, cookie *http.Cookie, body map[string]any) inventoryItemJSON {
	t.Helper()
	rec := call(t, h, http.MethodPost, "/api/v1/inventory", body, cookie, true)
	mustStatus(t, rec, http.StatusCreated)
	return decode[inventoryItemJSON](t, rec)
}

func listInventory(t *testing.T, h http.Handler, cookie *http.Cookie, query string) inventoryListJSON {
	t.Helper()
	rec := call(t, h, http.MethodGet, "/api/v1/inventory"+query, nil, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	return decode[inventoryListJSON](t, rec)
}

func listMovements(t *testing.T, h http.Handler, cookie *http.Cookie, itemID string) inventoryMovementListJSON {
	t.Helper()
	rec := call(t, h, http.MethodGet, "/api/v1/inventory/"+itemID+"/movements", nil, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	return decode[inventoryMovementListJSON](t, rec)
}

func TestInventoryLifecycle(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	item := createInventoryItem(t, h, cookie, map[string]any{
		"name":         "Arroz",
		"category":     "mercearia",
		"quantity":     2.0,
		"unit":         "kg",
		"location":     "pantry",
		"min_quantity": 1.0,
		"notes":        "pacote aberto",
	})
	if item.Name != "Arroz" || item.Quantity != 2 || item.Unit != "kg" {
		t.Fatalf("unexpected item: %#v", item)
	}
	if item.Category == nil || *item.Category != "mercearia" {
		t.Fatalf("category = %v", item.Category)
	}
	if item.Location == nil || *item.Location != "pantry" {
		t.Fatalf("location = %v", item.Location)
	}
	if item.MinQuantity == nil || *item.MinQuantity != 1 {
		t.Fatalf("min_quantity = %v", item.MinQuantity)
	}
	if item.Low {
		t.Fatal("2 kg with a 1 kg minimum should not be low")
	}

	rec := call(t, h, http.MethodGet, "/api/v1/inventory/"+item.ID, nil, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	if got := decode[inventoryItemJSON](t, rec); got.ID != item.ID {
		t.Fatalf("get returned %q", got.ID)
	}

	all := listInventory(t, h, cookie, "")
	if len(all.Items) != 1 || all.Items[0].ID != item.ID || all.NextCursor != nil {
		t.Fatalf("unexpected inventory: %#v", all)
	}

	for _, query := range []string{
		"?q=arr",
		"?q=ARROZ",
		"?category=mercearia",
		"?location=pantry",
		"?low=false",
	} {
		if got := listInventory(t, h, cookie, query); len(got.Items) != 1 {
			t.Fatalf("%s returned %d items", query, len(got.Items))
		}
	}
	for _, query := range []string{"?q=feijão", "?category=limpeza", "?location=fridge", "?low=true"} {
		if got := listInventory(t, h, cookie, query); len(got.Items) != 0 {
			t.Fatalf("%s returned %d items", query, len(got.Items))
		}
	}

	// The initial balance is auditable.
	movements := listMovements(t, h, cookie, item.ID)
	if len(movements.Items) != 1 {
		t.Fatalf("movements = %d, want 1", len(movements.Items))
	}
	initial := movements.Items[0]
	if initial.Reason != "initial" || initial.Delta != 2 || initial.QuantityAfter != 2 {
		t.Fatalf("unexpected initial movement: %#v", initial)
	}
	if initial.CreatedBy.DisplayName != "Ana" {
		t.Fatalf("movement author = %#v", initial.CreatedBy)
	}

	// Raising the minimum above the balance flips `low`.
	rec = call(t, h, http.MethodPatch, "/api/v1/inventory/"+item.ID, map[string]any{
		"name":         "Arroz integral",
		"min_quantity": 2.5,
	}, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	patched := decode[inventoryItemJSON](t, rec)
	if patched.Name != "Arroz integral" || !patched.Low {
		t.Fatalf("unexpected patched item: %#v", patched)
	}
	if patched.Category == nil || *patched.Category != "mercearia" || patched.Unit != "kg" {
		t.Fatalf("patch dropped fields: %#v", patched)
	}
	if got := listInventory(t, h, cookie, "?low=true"); len(got.Items) != 1 {
		t.Fatalf("low=true returned %d items", len(got.Items))
	}

	rec = call(t, h, http.MethodDelete, "/api/v1/inventory/"+item.ID, nil, cookie, true)
	mustStatus(t, rec, http.StatusNoContent)
	rec = call(t, h, http.MethodGet, "/api/v1/inventory/"+item.ID, nil, cookie, true)
	mustStatus(t, rec, http.StatusNotFound)
}

func TestInventoryNameUnitIsUnique(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	createInventoryItem(t, h, cookie, map[string]any{"name": "Arroz", "quantity": 1, "unit": "kg"})

	rec := call(t, h, http.MethodPost, "/api/v1/inventory",
		map[string]any{"name": " arroz ", "quantity": 1, "unit": "kg"}, cookie, true)
	mustStatus(t, rec, http.StatusConflict)

	// A different unit is a different product.
	createInventoryItem(t, h, cookie, map[string]any{"name": "Arroz", "quantity": 1, "unit": "un"})

	// Renaming into an existing key is a conflict too.
	other := createInventoryItem(t, h, cookie, map[string]any{"name": "Feijão", "quantity": 1, "unit": "kg"})
	rec = call(t, h, http.MethodPatch, "/api/v1/inventory/"+other.ID,
		map[string]any{"name": "Arroz"}, cookie, true)
	mustStatus(t, rec, http.StatusConflict)
}

func TestInventoryValidation(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	cases := []struct {
		name  string
		body  map[string]any
		field string
	}{
		{"missing name", map[string]any{}, "name"},
		{"blank name", map[string]any{"name": "  "}, "name"},
		{"long name", map[string]any{"name": strings.Repeat("a", 121)}, "name"},
		{"negative quantity", map[string]any{"name": "X", "quantity": -1}, "quantity"},
		{"huge quantity", map[string]any{"name": "X", "quantity": 1e12}, "quantity"},
		{"bad unit", map[string]any{"name": "X", "unit": "litro"}, "unit"},
		{"bad category", map[string]any{"name": "X", "category": "brinquedos"}, "category"},
		{"bad location", map[string]any{"name": "X", "location": "garagem"}, "location"},
		{"negative minimum", map[string]any{"name": "X", "min_quantity": -1}, "min_quantity"},
		{"long notes", map[string]any{"name": "X", "notes": strings.Repeat("a", 2001)}, "notes"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := call(t, h, http.MethodPost, "/api/v1/inventory", tc.body, cookie, true)
			mustStatus(t, rec, http.StatusBadRequest)
			if problem := decode[problemJSON](t, rec); problem.Errors[tc.field] == "" {
				t.Fatalf("errors[%q] missing: %#v", tc.field, problem.Errors)
			}
		})
	}

	rec := call(t, h, http.MethodPost, "/api/v1/inventory",
		map[string]any{"name": "X", "bogus": true}, cookie, true)
	mustStatus(t, rec, http.StatusBadRequest)

	for _, query := range []string{"?category=nope", "?location=nope", "?low=maybe"} {
		rec := call(t, h, http.MethodGet, "/api/v1/inventory"+query, nil, cookie, true)
		mustStatus(t, rec, http.StatusBadRequest)
	}

	// A minimum of zero means "no minimum" and is not stored.
	item := createInventoryItem(t, h, cookie, map[string]any{"name": "X", "min_quantity": 0})
	if item.MinQuantity != nil {
		t.Fatalf("min_quantity = %v, want nil", *item.MinQuantity)
	}
	if !item.Low {
		t.Fatal("quantity 0 should be low (needs restock)")
	}

	for _, path := range []string{"not-a-uuid", uuid.Must(uuid.NewV7()).String()} {
		for _, req := range []struct {
			method string
			path   string
			body   map[string]any
		}{
			{http.MethodGet, "/api/v1/inventory/" + path, nil},
			{http.MethodPatch, "/api/v1/inventory/" + path, map[string]any{"name": "Y"}},
			{http.MethodDelete, "/api/v1/inventory/" + path, nil},
			{http.MethodPost, "/api/v1/inventory/" + path + "/consume", map[string]any{"amount": 1}},
			{http.MethodPost, "/api/v1/inventory/" + path + "/adjust", map[string]any{"quantity": 1}},
			{http.MethodPost, "/api/v1/inventory/" + path + "/finish", nil},
			{http.MethodGet, "/api/v1/inventory/" + path + "/movements", nil},
		} {
			rec := call(t, h, req.method, req.path, req.body, cookie, true)
			mustStatus(t, rec, http.StatusNotFound)
		}
	}
}

func TestConsumeAndAdjust(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	item := createInventoryItem(t, h, cookie, map[string]any{"name": "Leite", "quantity": 2, "unit": "l"})

	rec := call(t, h, http.MethodPost, "/api/v1/inventory/"+item.ID+"/consume",
		map[string]any{"amount": 0.5, "note": "café"}, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	consumed := decode[inventoryItemJSON](t, rec)
	if consumed.Quantity != 1.5 {
		t.Fatalf("quantity = %v, want 1.5", consumed.Quantity)
	}

	// Over-consuming is refused.
	rec = call(t, h, http.MethodPost, "/api/v1/inventory/"+item.ID+"/consume",
		map[string]any{"amount": 2}, cookie, true)
	mustStatus(t, rec, http.StatusBadRequest)
	if problem := decode[problemJSON](t, rec); problem.Errors["amount"] == "" {
		t.Fatalf("expected amount error: %#v", problem.Errors)
	}
	for _, body := range []map[string]any{{"amount": 0}, {"amount": -1}, {}} {
		rec := call(t, h, http.MethodPost, "/api/v1/inventory/"+item.ID+"/consume", body, cookie, true)
		mustStatus(t, rec, http.StatusBadRequest)
	}

	// Adjust sets an absolute value and records the difference.
	rec = call(t, h, http.MethodPost, "/api/v1/inventory/"+item.ID+"/adjust",
		map[string]any{"quantity": 0.25, "note": "contagem"}, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	if got := decode[inventoryItemJSON](t, rec); got.Quantity != 0.25 {
		t.Fatalf("quantity = %v, want 0.25", got.Quantity)
	}

	rec = call(t, h, http.MethodPost, "/api/v1/inventory/"+item.ID+"/adjust",
		map[string]any{"quantity": 3}, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	if got := decode[inventoryItemJSON](t, rec); got.Quantity != 3 || got.Low {
		t.Fatalf("unexpected adjusted item: %#v", got)
	}

	rec = call(t, h, http.MethodPost, "/api/v1/inventory/"+item.ID+"/adjust",
		map[string]any{"quantity": -1}, cookie, true)
	mustStatus(t, rec, http.StatusBadRequest)

	movements := listMovements(t, h, cookie, item.ID)
	if len(movements.Items) != 4 {
		t.Fatalf("movements = %d, want 4: %#v", len(movements.Items), movements.Items)
	}
	// Newest first: adjust +2.75, adjust -1.25, consume -0.5, initial +2.
	wantDeltas := []float64{2.75, -1.25, -0.5, 2}
	for i, want := range wantDeltas {
		if movements.Items[i].Delta != want {
			t.Fatalf("movement %d delta = %v, want %v", i, movements.Items[i].Delta, want)
		}
	}
	if movements.Items[2].Reason != "consume" || movements.Items[2].Note != "café" {
		t.Fatalf("unexpected consume movement: %#v", movements.Items[2])
	}
	if movements.Items[2].QuantityAfter != 1.5 {
		t.Fatalf("consume quantity_after = %v", movements.Items[2].QuantityAfter)
	}

	// Consuming everything leaves the item at zero and low.
	rec = call(t, h, http.MethodPost, "/api/v1/inventory/"+item.ID+"/consume",
		map[string]any{"amount": 3}, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	empty := decode[inventoryItemJSON](t, rec)
	if empty.Quantity != 0 || !empty.Low {
		t.Fatalf("unexpected empty item: %#v", empty)
	}
}

func TestFinishAddsToOpenList(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	item := createInventoryItem(t, h, cookie, map[string]any{
		"name": "Café", "quantity": 1, "unit": "pack", "category": "mercearia",
	})

	rec := call(t, h, http.MethodPost, "/api/v1/inventory/"+item.ID+"/finish", nil, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	finished := decode[finishJSON](t, rec)
	if finished.Item.Quantity != 0 || !finished.Item.Low {
		t.Fatalf("finish did not zero the item: %#v", finished.Item)
	}
	if !finished.ShoppingItemCreated || finished.ListID == "" {
		t.Fatalf("unexpected finish payload: %#v", finished)
	}

	lists := decode[shoppingListListJSON](t,
		call(t, h, http.MethodGet, "/api/v1/shopping-lists?status=open", nil, cookie, true))
	if len(lists.Items) != 1 || lists.Items[0].ID != finished.ListID || lists.Items[0].Name != "Compras" {
		t.Fatalf("open list = %#v", lists.Items)
	}
	items := listShoppingItems(t, h, cookie, finished.ListID)
	if len(items.Items) != 1 {
		t.Fatalf("shopping items = %d, want 1", len(items.Items))
	}
	added := items.Items[0]
	if added.Name != "Café" || added.QuantityValue == nil || *added.QuantityValue != 1 {
		t.Fatalf("unexpected shopping item: %#v", added)
	}
	if added.Unit == nil || *added.Unit != "pack" || added.Category == nil || *added.Category != "mercearia" {
		t.Fatalf("unit/category not copied: %#v", added)
	}

	// Finishing again must not duplicate the list item.
	rec = call(t, h, http.MethodPost, "/api/v1/inventory/"+item.ID+"/finish", nil, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	if again := decode[finishJSON](t, rec); again.ShoppingItemCreated {
		t.Fatal("finish duplicated the shopping item")
	}
	if got := listShoppingItems(t, h, cookie, finished.ListID); len(got.Items) != 1 {
		t.Fatalf("shopping items after second finish = %d", len(got.Items))
	}

	// The movement records the zeroing.
	movements := listMovements(t, h, cookie, item.ID)
	if len(movements.Items) != 2 || movements.Items[0].Delta != -1 || movements.Items[0].Note != "acabou" {
		t.Fatalf("unexpected movements: %#v", movements.Items)
	}
}

func TestCheckoutStoresCheckedItems(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	list := createShoppingList(t, h, cookie, map[string]any{"name": "Mercado"})
	rice := createShoppingItem(t, h, cookie, list.ID, map[string]any{
		"name": "Arroz", "quantity_value": 2.0, "unit": "kg", "category": "mercearia",
	})
	milk := createShoppingItem(t, h, cookie, list.ID, map[string]any{"name": "Leite"})
	bread := createShoppingItem(t, h, cookie, list.ID, map[string]any{"name": "Pão"})

	for _, id := range []string{rice.ID, milk.ID} {
		rec := call(t, h, http.MethodPost, "/api/v1/items/"+id+"/check", nil, cookie, true)
		mustStatus(t, rec, http.StatusOK)
	}

	rec := call(t, h, http.MethodPost, "/api/v1/shopping-lists/"+list.ID+"/checkout", nil, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	if got := decode[checkoutJSON](t, rec); got.Stored != 2 {
		t.Fatalf("stored = %d, want 2", got.Stored)
	}

	stock := listInventory(t, h, cookie, "")
	if len(stock.Items) != 2 {
		t.Fatalf("inventory = %d items: %#v", len(stock.Items), stock.Items)
	}
	byName := map[string]inventoryItemJSON{}
	for _, item := range stock.Items {
		byName[item.Name] = item
	}
	if byName["Arroz"].Quantity != 2 || byName["Arroz"].Unit != "kg" {
		t.Fatalf("rice stock = %#v", byName["Arroz"])
	}
	if byName["Leite"].Quantity != 1 || byName["Leite"].Unit != "un" {
		t.Fatalf("milk stock = %#v", byName["Leite"])
	}

	remaining := listShoppingItems(t, h, cookie, list.ID)
	if len(remaining.Items) != 1 || remaining.Items[0].ID != bread.ID {
		t.Fatalf("checked items were not removed: %#v", remaining.Items)
	}

	movements := listMovements(t, h, cookie, byName["Arroz"].ID)
	if len(movements.Items) != 1 || movements.Items[0].Reason != "purchase" || movements.Items[0].Delta != 2 {
		t.Fatalf("unexpected purchase movements: %#v", movements.Items)
	}

	// Re-running checkout stores nothing.
	rec = call(t, h, http.MethodPost, "/api/v1/shopping-lists/"+list.ID+"/checkout", nil, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	if got := decode[checkoutJSON](t, rec); got.Stored != 0 {
		t.Fatalf("second checkout stored = %d", got.Stored)
	}
	if got := listInventory(t, h, cookie, ""); len(got.Items) != 2 {
		t.Fatalf("second checkout changed the stock: %#v", got.Items)
	}
	if got := listMovements(t, h, cookie, byName["Arroz"].ID); len(got.Items) != 1 {
		t.Fatalf("second checkout added movements: %#v", got.Items)
	}

	// A second purchase merges into the same row.
	more := createShoppingItem(t, h, cookie, list.ID, map[string]any{
		"name": "Arroz", "quantity_value": 1.0, "unit": "kg",
	})
	rec = call(t, h, http.MethodPost, "/api/v1/items/"+more.ID+"/check", nil, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	rec = call(t, h, http.MethodPost, "/api/v1/shopping-lists/"+list.ID+"/checkout", nil, cookie, true)
	mustStatus(t, rec, http.StatusOK)

	stock = listInventory(t, h, cookie, "?q=arroz")
	if len(stock.Items) != 1 || stock.Items[0].Quantity != 3 {
		t.Fatalf("merge failed: %#v", stock.Items)
	}
	if movs := listMovements(t, h, cookie, byName["Arroz"].ID); len(movs.Items) != 2 {
		t.Fatalf("purchase movements = %d, want 2", len(movs.Items))
	}
}

func TestShoppingStructuredQuantity(t *testing.T) {
	h := newHandler(t)
	cookie := setupOwner(t, h)

	list := createShoppingList(t, h, cookie, map[string]any{"name": "Mercado"})

	item := createShoppingItem(t, h, cookie, list.ID, map[string]any{
		"name": "Café", "quantity_value": 2.5, "unit": "kg",
	})
	if item.QuantityValue == nil || *item.QuantityValue != 2.5 || item.Unit == nil || *item.Unit != "kg" {
		t.Fatalf("structured quantity = %#v", item)
	}

	// Missing unit defaults to "un".
	unitless := createShoppingItem(t, h, cookie, list.ID, map[string]any{
		"name": "Pão", "quantity_value": 2.0,
	})
	if unitless.Unit == nil || *unitless.Unit != "un" {
		t.Fatalf("default unit = %v", unitless.Unit)
	}

	rec := call(t, h, http.MethodPost, "/api/v1/shopping-lists/"+list.ID+"/items",
		map[string]any{"name": "X", "quantity_value": 1.0, "unit": "litro"}, cookie, true)
	mustStatus(t, rec, http.StatusBadRequest)
	if problem := decode[problemJSON](t, rec); problem.Errors["unit"] == "" {
		t.Fatalf("expected unit error: %#v", problem.Errors)
	}

	rec = call(t, h, http.MethodPost, "/api/v1/shopping-lists/"+list.ID+"/items",
		map[string]any{"name": "X", "quantity_value": -1.0}, cookie, true)
	mustStatus(t, rec, http.StatusBadRequest)

	// Zero clears both fields (used by the edit dialog).
	rec = call(t, h, http.MethodPatch, "/api/v1/items/"+item.ID, map[string]any{
		"quantity_value": 0,
	}, cookie, true)
	mustStatus(t, rec, http.StatusOK)
	cleared := decode[shoppingItemJSON](t, rec)
	if cleared.QuantityValue != nil || cleared.Unit != nil {
		t.Fatalf("quantity was not cleared: %#v", cleared)
	}
}

func TestInventoryIsScopedToHousehold(t *testing.T) {
	h, pool := newHandlerWithPool(t)
	owner := setupOwner(t, h)

	item := createInventoryItem(t, h, owner, map[string]any{"name": "Café", "quantity": 2})
	list := createShoppingList(t, h, owner, map[string]any{"name": "Mercado"})
	shoppingItem := createShoppingItem(t, h, owner, list.ID, map[string]any{"name": "Café"})
	rec := call(t, h, http.MethodPost, "/api/v1/items/"+shoppingItem.ID+"/check", nil, owner, true)
	mustStatus(t, rec, http.StatusOK)

	seedHouseholdUser(t, pool, "outra@example.com")
	other := loginAs(t, h, "outra@example.com", "senha-forte-123")

	if got := listInventory(t, h, other, ""); len(got.Items) != 0 {
		t.Fatalf("other household sees stock: %#v", got.Items)
	}

	for _, req := range []struct {
		method string
		path   string
		body   map[string]any
	}{
		{http.MethodGet, "/api/v1/inventory/" + item.ID, nil},
		{http.MethodPatch, "/api/v1/inventory/" + item.ID, map[string]any{"name": "Invadido"}},
		{http.MethodDelete, "/api/v1/inventory/" + item.ID, nil},
		{http.MethodPost, "/api/v1/inventory/" + item.ID + "/consume", map[string]any{"amount": 1}},
		{http.MethodPost, "/api/v1/inventory/" + item.ID + "/adjust", map[string]any{"quantity": 0}},
		{http.MethodPost, "/api/v1/inventory/" + item.ID + "/finish", nil},
		{http.MethodGet, "/api/v1/inventory/" + item.ID + "/movements", nil},
		{http.MethodPost, "/api/v1/shopping-lists/" + list.ID + "/checkout", nil},
	} {
		rec := call(t, h, req.method, req.path, req.body, other, true)
		mustStatus(t, rec, http.StatusNotFound)
	}

	// The owner's data is untouched and the checkout still works.
	got := decode[inventoryItemJSON](t, call(t, h, http.MethodGet, "/api/v1/inventory/"+item.ID, nil, owner, true))
	if got.Name != "Café" || got.Quantity != 2 {
		t.Fatalf("owner item was modified: %#v", got)
	}
	rec = call(t, h, http.MethodPost, "/api/v1/shopping-lists/"+list.ID+"/checkout", nil, owner, true)
	mustStatus(t, rec, http.StatusOK)
	if got := decode[checkoutJSON](t, rec); got.Stored != 1 {
		t.Fatalf("owner checkout stored = %d", got.Stored)
	}
}

func TestBothMembersShareInventory(t *testing.T) {
	h := newHandler(t)
	owner := setupOwner(t, h)
	member := joinHousehold(t, h, owner, "bia@example.com", "Bia")

	item := createInventoryItem(t, h, owner, map[string]any{"name": "Leite", "quantity": 2, "unit": "l"})

	if got := listInventory(t, h, member, ""); len(got.Items) != 1 || got.Items[0].ID != item.ID {
		t.Fatalf("member does not see the stock: %#v", got.Items)
	}

	rec := call(t, h, http.MethodPost, "/api/v1/inventory/"+item.ID+"/consume",
		map[string]any{"amount": 1}, member, true)
	mustStatus(t, rec, http.StatusOK)

	rec = call(t, h, http.MethodGet, "/api/v1/inventory/"+item.ID, nil, owner, true)
	mustStatus(t, rec, http.StatusOK)
	if got := decode[inventoryItemJSON](t, rec); got.Quantity != 1 {
		t.Fatalf("owner quantity = %v, want 1", got.Quantity)
	}

	movements := listMovements(t, h, owner, item.ID)
	if len(movements.Items) != 2 || movements.Items[0].CreatedBy.DisplayName != "Bia" {
		t.Fatalf("owner movements = %#v", movements.Items)
	}
}

func TestInventoryRequiresAuthentication(t *testing.T) {
	h := newHandler(t)
	itemID := uuid.Must(uuid.NewV7()).String()
	listID := uuid.Must(uuid.NewV7()).String()

	for _, req := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/inventory"},
		{http.MethodPost, "/api/v1/inventory"},
		{http.MethodGet, "/api/v1/inventory/" + itemID},
		{http.MethodGet, "/api/v1/inventory/" + itemID + "/movements"},
		{http.MethodPost, "/api/v1/shopping-lists/" + listID + "/checkout"},
	} {
		rec := call(t, h, req.method, req.path, map[string]any{"name": "X"}, nil, true)
		mustStatus(t, rec, http.StatusUnauthorized)
	}
}
