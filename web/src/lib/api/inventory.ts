import { api } from './client';
import type { MemberRef } from './tasks';
import type { ShoppingCategory, ShoppingUnit } from './shopping';

export type InventoryLocation = 'pantry' | 'fridge' | 'freezer' | 'other';

export const INVENTORY_LOCATIONS = ['pantry', 'fridge', 'freezer', 'other'] as const;

export const LOCATION_LABELS: Record<InventoryLocation, string> = {
	pantry: 'Despensa',
	fridge: 'Geladeira',
	freezer: 'Freezer',
	other: 'Outro'
};

export type MovementReason = 'purchase' | 'consume' | 'adjust' | 'discard' | 'initial';

export const MOVEMENT_LABELS: Record<MovementReason, string> = {
	purchase: 'Compra',
	consume: 'Consumo',
	adjust: 'Ajuste',
	discard: 'Descarte',
	initial: 'Inicial'
};

export type InventoryItem = {
	id: string;
	name: string;
	category: ShoppingCategory | null;
	quantity: number;
	unit: ShoppingUnit;
	location: InventoryLocation | null;
	minQuantity: number | null;
	low: boolean;
	notes: string;
	createdBy: string;
	updatedBy: string | null;
	createdAt: string;
	updatedAt: string;
};

export type InventoryMovement = {
	id: string;
	itemId: string;
	delta: number;
	quantityAfter: number;
	reason: MovementReason;
	note: string;
	createdBy: MemberRef;
	createdAt: string;
};

export type InventoryItemInput = {
	name?: string;
	category?: ShoppingCategory | null;
	quantity?: number;
	unit?: ShoppingUnit;
	location?: InventoryLocation | null;
	minQuantity?: number | null;
	notes?: string;
};

export type InventoryFilters = {
	q?: string;
	category?: ShoppingCategory;
	location?: InventoryLocation;
	low?: boolean;
};

export type FinishResult = {
	item: InventoryItem;
	listId: string;
	shoppingItemCreated: boolean;
};

type RawMember = { id: string; display_name: string };

type RawItem = {
	id: string;
	name: string;
	category: string | null;
	quantity: number;
	unit: string;
	location: string | null;
	min_quantity: number | null;
	low: boolean;
	notes: string;
	created_by: string;
	updated_by: string | null;
	created_at: string;
	updated_at: string;
};

type RawMovement = {
	id: string;
	inventory_item_id: string;
	delta: number;
	quantity_after: number;
	reason: string;
	note: string;
	created_by: RawMember;
	created_at: string;
};

type RawCollection<T> = { items: T[]; next_cursor: string | null };

type RawFinish = {
	item: RawItem;
	list_id: string;
	shopping_item_created: boolean;
};

const CATEGORIES: ShoppingCategory[] = [
	'hortifruti',
	'açougue',
	'padaria',
	'mercearia',
	'limpeza',
	'higiene',
	'pet',
	'outros'
];

const UNITS: ShoppingUnit[] = ['un', 'kg', 'g', 'l', 'ml', 'pack', 'cx'];

const REASONS: MovementReason[] = ['purchase', 'consume', 'adjust', 'discard', 'initial'];

function toCategory(value: string | null): ShoppingCategory | null {
	return value && CATEGORIES.includes(value as ShoppingCategory)
		? (value as ShoppingCategory)
		: null;
}

function toUnit(value: string): ShoppingUnit {
	return UNITS.includes(value as ShoppingUnit) ? (value as ShoppingUnit) : 'un';
}

function toLocation(value: string | null): InventoryLocation | null {
	return value && INVENTORY_LOCATIONS.includes(value as InventoryLocation)
		? (value as InventoryLocation)
		: null;
}

function toReason(value: string): MovementReason {
	return REASONS.includes(value as MovementReason) ? (value as MovementReason) : 'adjust';
}

function toItem(raw: RawItem): InventoryItem {
	return {
		id: raw.id,
		name: raw.name,
		category: toCategory(raw.category),
		quantity: raw.quantity,
		unit: toUnit(raw.unit),
		location: toLocation(raw.location),
		minQuantity: raw.min_quantity,
		low: raw.low,
		notes: raw.notes,
		createdBy: raw.created_by,
		updatedBy: raw.updated_by,
		createdAt: raw.created_at,
		updatedAt: raw.updated_at
	};
}

function toMovement(raw: RawMovement): InventoryMovement {
	return {
		id: raw.id,
		itemId: raw.inventory_item_id,
		delta: raw.delta,
		quantityAfter: raw.quantity_after,
		reason: toReason(raw.reason),
		note: raw.note,
		createdBy: { id: raw.created_by.id, displayName: raw.created_by.display_name },
		createdAt: raw.created_at
	};
}

function toPayload(input: InventoryItemInput): Record<string, unknown> {
	const payload: Record<string, unknown> = {};

	if (input.name !== undefined) payload.name = input.name;
	if (input.category !== undefined) payload.category = input.category ?? '';
	if (input.quantity !== undefined) payload.quantity = input.quantity;
	if (input.unit !== undefined) payload.unit = input.unit;
	if (input.location !== undefined) payload.location = input.location ?? '';
	if (input.minQuantity !== undefined) payload.min_quantity = input.minQuantity ?? 0;
	if (input.notes !== undefined) payload.notes = input.notes;

	return payload;
}

function buildQuery(filters: InventoryFilters): string {
	const query = new URLSearchParams();
	if (filters.q) query.set('q', filters.q);
	if (filters.category) query.set('category', filters.category);
	if (filters.location) query.set('location', filters.location);
	if (filters.low) query.set('low', 'true');
	return query.size > 0 ? `?${query.toString()}` : '';
}

export async function listInventory(filters: InventoryFilters = {}): Promise<InventoryItem[]> {
	const body = await api<RawCollection<RawItem>>(`/inventory${buildQuery(filters)}`);
	return body.items.map(toItem);
}

export async function getInventoryItem(id: string): Promise<InventoryItem> {
	const raw = await api<RawItem>(`/inventory/${encodeURIComponent(id)}`);
	return toItem(raw);
}

export async function createInventoryItem(input: InventoryItemInput): Promise<InventoryItem> {
	const raw = await api<RawItem>('/inventory', {
		method: 'POST',
		body: JSON.stringify(toPayload(input))
	});
	return toItem(raw);
}

export async function updateInventoryItem(
	id: string,
	input: InventoryItemInput
): Promise<InventoryItem> {
	const raw = await api<RawItem>(`/inventory/${encodeURIComponent(id)}`, {
		method: 'PATCH',
		body: JSON.stringify(toPayload(input))
	});
	return toItem(raw);
}

export async function deleteInventoryItem(id: string): Promise<void> {
	await api<void>(`/inventory/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export async function consumeInventoryItem(
	id: string,
	amount: number,
	note = ''
): Promise<InventoryItem> {
	const raw = await api<RawItem>(`/inventory/${encodeURIComponent(id)}/consume`, {
		method: 'POST',
		body: JSON.stringify({ amount, note })
	});
	return toItem(raw);
}

export async function adjustInventoryItem(
	id: string,
	quantity: number,
	note = ''
): Promise<InventoryItem> {
	const raw = await api<RawItem>(`/inventory/${encodeURIComponent(id)}/adjust`, {
		method: 'POST',
		body: JSON.stringify({ quantity, note })
	});
	return toItem(raw);
}

export async function finishInventoryItem(id: string): Promise<FinishResult> {
	const raw = await api<RawFinish>(`/inventory/${encodeURIComponent(id)}/finish`, {
		method: 'POST'
	});
	return {
		item: toItem(raw.item),
		listId: raw.list_id,
		shoppingItemCreated: raw.shopping_item_created
	};
}

export async function listInventoryMovements(id: string): Promise<InventoryMovement[]> {
	const body = await api<RawCollection<RawMovement>>(
		`/inventory/${encodeURIComponent(id)}/movements`
	);
	return body.items.map(toMovement);
}
