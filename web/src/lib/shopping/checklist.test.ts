import { describe, expect, it } from 'vitest';
import type { ShoppingItem } from '../api/shopping';
import {
	availableFilters,
	filterItems,
	filterLabel,
	initial,
	progress,
	splitItems
} from './checklist';

function makeItem(partial: Partial<ShoppingItem>): ShoppingItem {
	return {
		id: partial.id ?? 'item-1',
		listId: 'list-1',
		name: partial.name ?? 'Leite',
		quantity: partial.quantity ?? null,
		quantityValue: partial.quantityValue ?? null,
		unit: partial.unit ?? null,
		category: partial.category ?? null,
		position: partial.position ?? 0,
		checked: partial.checked ?? false,
		checkedBy: partial.checkedBy ?? null,
		checkedAt: partial.checkedAt ?? null,
		createdBy: { id: 'user-1', displayName: 'Ana' },
		createdAt: '2026-11-30T15:00:00Z'
	};
}

describe('checklist helpers', () => {
	it('counts the cart progress', () => {
		const items = [
			makeItem({ id: '1', checked: true }),
			makeItem({ id: '2' }),
			makeItem({ id: '3', checked: true })
		];
		expect(progress(items)).toEqual({ checked: 2, total: 3 });
		expect(progress([])).toEqual({ checked: 0, total: 0 });
	});

	it('splits checked and open items', () => {
		const open = makeItem({ id: 'open' });
		const checked = makeItem({ id: 'checked', checked: true });
		const split = splitItems([checked, open]);
		expect(split.open.map((item) => item.id)).toEqual(['open']);
		expect(split.checked.map((item) => item.id)).toEqual(['checked']);
	});

	it('lists only categories present in the open items, in canonical order', () => {
		const items = [
			makeItem({ id: '1', category: 'limpeza' }),
			makeItem({ id: '2', category: 'hortifruti' }),
			makeItem({ id: '3', category: null }),
			makeItem({ id: '4', category: 'pet', checked: true })
		];
		expect(availableFilters(items)).toEqual(['all', 'hortifruti', 'limpeza', 'none']);
		expect(availableFilters([])).toEqual(['all']);
	});

	it('labels filters in pt-BR', () => {
		expect(filterLabel('all')).toBe('Todos');
		expect(filterLabel('none')).toBe('Sem categoria');
		expect(filterLabel('açougue')).toBe('Açougue');
	});

	it('filters by category', () => {
		const items = [
			makeItem({ id: '1', category: 'padaria', checked: true }),
			makeItem({ id: '2', category: 'padaria' }),
			makeItem({ id: '3', category: null }),
			makeItem({ id: '4', category: 'pet' })
		];
		expect(filterItems(items, 'all').map((item) => item.id)).toEqual(['1', '2', '3', '4']);
		expect(filterItems(items, 'padaria').map((item) => item.id)).toEqual(['1', '2']);
		expect(filterItems(items, 'none').map((item) => item.id)).toEqual(['3']);
	});

	it('derives the member initial', () => {
		expect(initial('Ana')).toBe('A');
		expect(initial('  bianca ')).toBe('B');
		expect(initial('')).toBe('');
	});
});
