import {
	SHOPPING_CATEGORIES,
	SHOPPING_CATEGORY_LABELS,
	type ShoppingCategory,
	type ShoppingItem
} from '../api/shopping';

/** CategoryFilter is what the chips row selects. */
export type CategoryFilter = 'all' | ShoppingCategory | 'none';

export type Progress = { checked: number; total: number };

/** progress feeds the "7 de 12" counter on both shopping screens. */
export function progress(items: ShoppingItem[]): Progress {
	let checked = 0;
	for (const item of items) {
		if (item.checked) {
			checked += 1;
		}
	}
	return { checked, total: items.length };
}

/** splitItems separates the open list from the collapsed "no carrinho" group. */
export function splitItems(items: ShoppingItem[]): {
	open: ShoppingItem[];
	checked: ShoppingItem[];
} {
	return {
		open: items.filter((item) => !item.checked),
		checked: items.filter((item) => item.checked)
	};
}

/**
 * availableFilters lists "Todos" plus only the categories present in the open
 * items, so the chips row stays short on a phone.
 */
export function availableFilters(items: ShoppingItem[]): CategoryFilter[] {
	const present = new Set(items.filter((item) => !item.checked).map((item) => item.category));
	const filters: CategoryFilter[] = ['all'];

	for (const category of SHOPPING_CATEGORIES) {
		if (present.has(category)) {
			filters.push(category);
		}
	}
	if (present.has(null)) {
		filters.push('none');
	}

	return filters;
}

/** filterLabel is the chip text in pt-BR. */
export function filterLabel(filter: CategoryFilter): string {
	if (filter === 'all') {
		return 'Todos';
	}
	if (filter === 'none') {
		return 'Sem categoria';
	}
	return SHOPPING_CATEGORY_LABELS[filter];
}

/** filterItems applies the selected chip to the open items. */
export function filterItems(items: ShoppingItem[], filter: CategoryFilter): ShoppingItem[] {
	if (filter === 'all') {
		return items;
	}
	if (filter === 'none') {
		return items.filter((item) => item.category === null);
	}
	return items.filter((item) => item.category === filter);
}

/** initial is the letter shown in the round member badges. */
export function initial(name: string): string {
	return name.trim().charAt(0).toUpperCase();
}
