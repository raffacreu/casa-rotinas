import {
	SHOPPING_CATEGORY_LABELS,
	SHOPPING_UNIT_LABELS,
	type ShoppingCategory,
	type ShoppingUnit
} from '../api/shopping';
import { LOCATION_LABELS, type InventoryItem, type InventoryLocation } from '../api/inventory';

const NUMBER = new Intl.NumberFormat('pt-BR', { maximumFractionDigits: 3 });

/** formatQuantity renders 2 -> "2" and 1.5 -> "1,5". */
export function formatQuantity(value: number): string {
	return NUMBER.format(value);
}

/** quantityLabel is "1,5 kg"-style text used in rows and the history dialog. */
export function quantityLabel(value: number, unit: ShoppingUnit): string {
	return `${formatQuantity(value)} ${SHOPPING_UNIT_LABELS[unit]}`;
}

export function locationLabel(location: InventoryLocation | null): string {
	return location ? LOCATION_LABELS[location] : 'Sem local';
}

export function categoryLabel(category: ShoppingCategory | null): string {
	return category ? SHOPPING_CATEGORY_LABELS[category] : 'Sem categoria';
}

export function signedQuantity(delta: number, unit: ShoppingUnit): string {
	const sign = delta < 0 ? '−' : '+';
	return `${sign}${quantityLabel(Math.abs(delta), unit)}`;
}

export type InventoryGroups = {
	empty: InventoryItem[];
	low: InventoryItem[];
	ok: InventoryItem[];
};

/** groupInventory splits the stock into "sem estoque", "acabando" and the rest. */
export function groupInventory(items: InventoryItem[]): InventoryGroups {
	const empty: InventoryItem[] = [];
	const low: InventoryItem[] = [];
	const ok: InventoryItem[] = [];

	for (const item of items) {
		if (item.quantity === 0) {
			empty.push(item);
		} else if (item.minQuantity !== null && item.quantity <= item.minQuantity) {
			low.push(item);
		} else {
			ok.push(item);
		}
	}

	return { empty, low, ok };
}

export type InventoryFilter = {
	search: string;
	category: ShoppingCategory | 'all';
	location: InventoryLocation | 'all';
};

/** filterInventory is the client-side search/filter used by the stock screen. */
export function filterInventory(items: InventoryItem[], filter: InventoryFilter): InventoryItem[] {
	const term = filter.search.trim().toLocaleLowerCase('pt-BR');

	return items.filter((item) => {
		if (term && !item.name.toLocaleLowerCase('pt-BR').includes(term)) {
			return false;
		}
		if (filter.category !== 'all' && item.category !== filter.category) {
			return false;
		}
		if (filter.location !== 'all' && item.location !== filter.location) {
			return false;
		}
		return true;
	});
}
