import { describe, expect, it } from 'vitest';
import {
	addDays,
	diffDays,
	formatLong,
	formatNumeric,
	formatShort,
	formatWeekday,
	isValidDate,
	todayIn,
	weekdayIndex
} from './dates';

describe('isValidDate', () => {
	it('accepts real calendar dates', () => {
		expect(isValidDate('2026-11-30')).toBe(true);
		expect(isValidDate('2028-02-29')).toBe(true);
	});

	it('rejects malformed or impossible dates', () => {
		expect(isValidDate('2026-11-31')).toBe(false);
		expect(isValidDate('2027-02-29')).toBe(false);
		expect(isValidDate('30/11/2026')).toBe(false);
		expect(isValidDate('')).toBe(false);
	});
});

describe('todayIn', () => {
	it('resolves the calendar date in the household timezone', () => {
		// 2026-11-30 02:00 UTC is still 2026-11-29 in Sao Paulo.
		const instant = new Date('2026-11-30T02:00:00Z');
		expect(todayIn('America/Sao_Paulo', instant)).toBe('2026-11-29');
		expect(todayIn('UTC', instant)).toBe('2026-11-30');
		expect(todayIn('Asia/Tokyo', instant)).toBe('2026-11-30');
	});
});

describe('addDays', () => {
	it('crosses months, years and leap days', () => {
		expect(addDays('2026-11-30', 1)).toBe('2026-12-01');
		expect(addDays('2026-12-31', 1)).toBe('2027-01-01');
		expect(addDays('2028-02-28', 1)).toBe('2028-02-29');
		expect(addDays('2026-03-01', -1)).toBe('2026-02-28');
		expect(addDays('2026-11-30', 56)).toBe('2027-01-25');
	});
});

describe('diffDays', () => {
	it('counts calendar days in both directions', () => {
		expect(diffDays('2026-11-30', '2026-12-01')).toBe(1);
		expect(diffDays('2026-11-27', '2026-11-30')).toBe(3);
		expect(diffDays('2026-11-30', '2026-11-27')).toBe(-3);
		expect(diffDays('2026-11-30', '2026-11-30')).toBe(0);
		expect(diffDays('2025-10-26', '2026-11-30')).toBe(400);
	});
});

describe('weekdayIndex', () => {
	it('returns 0 for Sunday and 6 for Saturday', () => {
		expect(weekdayIndex('2026-11-29')).toBe(0);
		expect(weekdayIndex('2026-11-30')).toBe(1);
		expect(weekdayIndex('2026-12-05')).toBe(6);
	});
});

describe('formatting', () => {
	it('formats dates in pt-BR', () => {
		expect(formatShort('2026-11-30')).toBe('30/11');
		expect(formatNumeric('2026-11-30')).toBe('30/11/2026');
		expect(formatLong('2026-11-30')).toBe('segunda-feira, 30 de novembro');
		expect(formatWeekday('2026-11-30')).toBe('seg.');
	});
});
