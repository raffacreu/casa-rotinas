import { describe, expect, it } from 'vitest';
import type { InventoryItem } from '../api/inventory';
import {
	filterInventory,
	formatQuantity,
	groupInventory,
	locationLabel,
	quantityLabel,
	signedQuantity
} from './helpers';

function makeItem(partial: Partial<InventoryItem>): InventoryItem {
	return {
		id: partial.id ?? 'item-1',
		name: partial.name ?? 'Arroz',
		category: partial.category ?? null,
		quantity: partial.quantity ?? 1,
		unit: partial.unit ?? 'kg',
		location: partial.location ?? null,
		minQuantity: partial.minQuantity ?? null,
		low: partial.low ?? false,
		notes: '',
		createdBy: 'user-1',
		updatedBy: null,
		createdAt: '2026-11-30T15:00:00Z',
		updatedAt: '2026-11-30T15:00:00Z'
	};
}

describe('inventory helpers', () => {
	it('formats quantities in pt-BR', () => {
		expect(formatQuantity(2)).toBe('2');
		expect(formatQuantity(1.5)).toBe('1,5');
		expect(formatQuantity(0.25)).toBe('0,25');
	});

	it('labels quantities with units', () => {
		expect(quantityLabel(1.5, 'kg')).toBe('1,5 kg');
		expect(quantityLabel(2, 'pack')).toBe('2 pacote');
		expect(quantityLabel(1, 'l')).toBe('1 L');
	});

	it('labels locations and signed deltas', () => {
		expect(locationLabel('fridge')).toBe('Geladeira');
		expect(locationLabel(null)).toBe('Sem local');
		expect(signedQuantity(2, 'un')).toBe('+2 un');
		expect(signedQuantity(-0.5, 'kg')).toBe('−0,5 kg');
	});

	it('groups empty, low and ok items', () => {
		const items = [
			makeItem({ id: 'empty', quantity: 0 }),
			makeItem({ id: 'low', quantity: 1, minQuantity: 2 }),
			makeItem({ id: 'ok', quantity: 3, minQuantity: 2 }),
			makeItem({ id: 'no-min', quantity: 0.5 })
		];
		const groups = groupInventory(items);
		expect(groups.empty.map((item) => item.id)).toEqual(['empty']);
		expect(groups.low.map((item) => item.id)).toEqual(['low']);
		expect(groups.ok.map((item) => item.id)).toEqual(['ok', 'no-min']);
	});

	it('filters by search, category and location', () => {
		const items = [
			makeItem({ id: '1', name: 'Arroz', category: 'mercearia', location: 'pantry' }),
			makeItem({ id: '2', name: 'Arroz integral', category: 'mercearia', location: 'pantry' }),
			makeItem({ id: '3', name: 'Leite', category: 'outros', location: 'fridge' })
		];

		expect(
			filterInventory(items, { search: 'arroz', category: 'all', location: 'all' }).map(
				(item) => item.id
			)
		).toEqual(['1', '2']);
		expect(
			filterInventory(items, { search: '', category: 'outros', location: 'all' }).map(
				(item) => item.id
			)
		).toEqual(['3']);
		expect(
			filterInventory(items, { search: '', category: 'all', location: 'fridge' }).map(
				(item) => item.id
			)
		).toEqual(['3']);
		expect(
			filterInventory(items, { search: 'nada', category: 'all', location: 'all' })
		).toEqual([]);
	});
});
