import { api } from './client';
import type { MemberRef } from './tasks';

export type ShoppingListStatus = 'open' | 'archived';

export const SHOPPING_CATEGORIES = [
	'hortifruti',
	'açougue',
	'padaria',
	'mercearia',
	'limpeza',
	'higiene',
	'pet',
	'outros'
] as const;

export type ShoppingCategory = (typeof SHOPPING_CATEGORIES)[number];

export const SHOPPING_UNITS = ['un', 'kg', 'g', 'l', 'ml', 'pack', 'cx'] as const;

export type ShoppingUnit = (typeof SHOPPING_UNITS)[number];

/** SHOPPING_UNIT_LABELS is the pt-BR abbreviation shown next to quantities. */
export const SHOPPING_UNIT_LABELS: Record<ShoppingUnit, string> = {
	un: 'un',
	kg: 'kg',
	g: 'g',
	l: 'L',
	ml: 'ml',
	pack: 'pacote',
	cx: 'caixa'
};

/** SHOPPING_CATEGORY_LABELS is the pt-BR name shown in chips and item rows. */
export const SHOPPING_CATEGORY_LABELS: Record<ShoppingCategory, string> = {
	hortifruti: 'Hortifruti',
	'açougue': 'Açougue',
	padaria: 'Padaria',
	mercearia: 'Mercearia',
	limpeza: 'Limpeza',
	higiene: 'Higiene',
	pet: 'Pet',
	outros: 'Outros'
};

export type ShoppingList = {
	id: string;
	name: string;
	status: ShoppingListStatus;
	createdBy: string;
	archivedAt: string | null;
	createdAt: string;
	itemCount: number;
	checkedCount: number;
};

export type ShoppingItem = {
	id: string;
	listId: string;
	name: string;
	quantity: string | null;
	quantityValue: number | null;
	unit: ShoppingUnit | null;
	category: ShoppingCategory | null;
	position: number;
	checked: boolean;
	checkedBy: MemberRef | null;
	checkedAt: string | null;
	createdBy: MemberRef;
	createdAt: string;
};

export type ShoppingItemInput = {
	name?: string;
	quantity?: string | null;
	quantityValue?: number | null;
	unit?: ShoppingUnit | null;
	category?: ShoppingCategory | null;
	position?: number;
};

type RawMember = { id: string; display_name: string };

type RawList = {
	id: string;
	name: string;
	status: string;
	created_by: string;
	archived_at: string | null;
	created_at: string;
	item_count: number;
	checked_count: number;
};

type RawItem = {
	id: string;
	list_id: string;
	name: string;
	quantity: string | null;
	quantity_value: number | null;
	unit: string | null;
	category: string | null;
	position: number;
	checked: boolean;
	checked_by: RawMember | null;
	checked_at: string | null;
	created_by: RawMember;
	created_at: string;
};

type RawListCollection = {
	items: RawList[];
	next_cursor: string | null;
};

type RawItemCollection = {
	items: RawItem[];
	next_cursor: string | null;
};

function toStatus(value: string): ShoppingListStatus {
	return value === 'archived' ? 'archived' : 'open';
}

function toCategory(value: string | null): ShoppingCategory | null {
	return value && SHOPPING_CATEGORIES.includes(value as ShoppingCategory)
		? (value as ShoppingCategory)
		: null;
}

function toUnit(value: string | null): ShoppingUnit | null {
	return value && SHOPPING_UNITS.includes(value as ShoppingUnit)
		? (value as ShoppingUnit)
		: null;
}

function toMember(raw: RawMember | null): MemberRef | null {
	return raw ? { id: raw.id, displayName: raw.display_name } : null;
}

function toList(raw: RawList): ShoppingList {
	return {
		id: raw.id,
		name: raw.name,
		status: toStatus(raw.status),
		createdBy: raw.created_by,
		archivedAt: raw.archived_at,
		createdAt: raw.created_at,
		itemCount: raw.item_count,
		checkedCount: raw.checked_count
	};
}

function toItem(raw: RawItem): ShoppingItem {
	return {
		id: raw.id,
		listId: raw.list_id,
		name: raw.name,
		quantity: raw.quantity,
		quantityValue: raw.quantity_value,
		unit: toUnit(raw.unit),
		category: toCategory(raw.category),
		position: raw.position,
		checked: raw.checked,
		checkedBy: toMember(raw.checked_by),
		checkedAt: raw.checked_at,
		createdBy: toMember(raw.created_by) ?? { id: raw.created_by.id, displayName: '' },
		createdAt: raw.created_at
	};
}

/** toPayload maps camelCase input to the snake_case body the API expects. */
function toItemPayload(input: ShoppingItemInput): Record<string, unknown> {
	const payload: Record<string, unknown> = {};

	if (input.name !== undefined) payload.name = input.name;
	if (input.quantity !== undefined) payload.quantity = input.quantity ?? '';
	if (input.quantityValue !== undefined) payload.quantity_value = input.quantityValue ?? 0;
	if (input.unit !== undefined) payload.unit = input.unit ?? '';
	if (input.category !== undefined) payload.category = input.category ?? '';
	if (input.position !== undefined) payload.position = input.position;

	return payload;
}

export async function listShoppingLists(
	status: ShoppingListStatus | 'all' = 'open'
): Promise<ShoppingList[]> {
	const body = await api<RawListCollection>(
		`/shopping-lists?status=${encodeURIComponent(status)}`
	);
	return body.items.map(toList);
}

export async function getShoppingList(id: string): Promise<ShoppingList> {
	const raw = await api<RawList>(`/shopping-lists/${encodeURIComponent(id)}`);
	return toList(raw);
}

export async function createShoppingList(name: string): Promise<ShoppingList> {
	const raw = await api<RawList>('/shopping-lists', {
		method: 'POST',
		body: JSON.stringify({ name })
	});
	return toList(raw);
}

export async function updateShoppingList(
	id: string,
	input: { name?: string; status?: ShoppingListStatus }
): Promise<ShoppingList> {
	const raw = await api<RawList>(`/shopping-lists/${encodeURIComponent(id)}`, {
		method: 'PATCH',
		body: JSON.stringify(input)
	});
	return toList(raw);
}

export async function deleteShoppingList(id: string): Promise<void> {
	await api<void>(`/shopping-lists/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export async function listShoppingItems(listId: string): Promise<ShoppingItem[]> {
	const body = await api<RawItemCollection>(
		`/shopping-lists/${encodeURIComponent(listId)}/items`
	);
	return body.items.map(toItem);
}

export async function createShoppingItem(
	listId: string,
	input: ShoppingItemInput
): Promise<ShoppingItem> {
	const raw = await api<RawItem>(`/shopping-lists/${encodeURIComponent(listId)}/items`, {
		method: 'POST',
		body: JSON.stringify(toItemPayload(input))
	});
	return toItem(raw);
}

export async function updateShoppingItem(
	id: string,
	input: ShoppingItemInput
): Promise<ShoppingItem> {
	const raw = await api<RawItem>(`/items/${encodeURIComponent(id)}`, {
		method: 'PATCH',
		body: JSON.stringify(toItemPayload(input))
	});
	return toItem(raw);
}

export async function deleteShoppingItem(id: string): Promise<void> {
	await api<void>(`/items/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export async function checkShoppingItem(id: string): Promise<ShoppingItem> {
	const raw = await api<RawItem>(`/items/${encodeURIComponent(id)}/check`, {
		method: 'POST'
	});
	return toItem(raw);
}

export async function uncheckShoppingItem(id: string): Promise<ShoppingItem> {
	const raw = await api<RawItem>(`/items/${encodeURIComponent(id)}/uncheck`, {
		method: 'POST'
	});
	return toItem(raw);
}

export async function clearCheckedItems(listId: string): Promise<void> {
	await api<void>(`/shopping-lists/${encodeURIComponent(listId)}/clear-checked`, {
		method: 'POST'
	});
}

export async function checkoutShoppingList(listId: string): Promise<{ stored: number }> {
	return api<{ stored: number }>(`/shopping-lists/${encodeURIComponent(listId)}/checkout`, {
		method: 'POST'
	});
}
