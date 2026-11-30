import { describe, expect, it } from 'vitest';
import { buildRrule, humanize, parseRrule, weekdayOf, type Recurrence } from './rrule';

describe('buildRrule', () => {
	it('builds the strings the backend accepts', () => {
		expect(buildRrule({ freq: 'DAILY', interval: 1, end: { type: 'never' } })).toBe('FREQ=DAILY');
		expect(buildRrule({ freq: 'DAILY', interval: 3, end: { type: 'never' } })).toBe(
			'FREQ=DAILY;INTERVAL=3'
		);
		expect(
			buildRrule({ freq: 'WEEKLY', interval: 1, byweekday: ['TH', 'TU'], end: { type: 'never' } })
		).toBe('FREQ=WEEKLY;BYDAY=TU,TH');
		expect(
			buildRrule({
				freq: 'WEEKLY',
				interval: 2,
				byweekday: ['MO'],
				end: { type: 'count', count: 5 }
			})
		).toBe('FREQ=WEEKLY;INTERVAL=2;BYDAY=MO;COUNT=5');
		expect(
			buildRrule({ freq: 'MONTHLY', interval: 1, bymonthday: 15, end: { type: 'never' } })
		).toBe('FREQ=MONTHLY;BYMONTHDAY=15');
		expect(
			buildRrule({
				freq: 'MONTHLY',
				interval: 6,
				bymonthday: 1,
				end: { type: 'until', date: '2027-12-31' }
			})
		).toBe('FREQ=MONTHLY;INTERVAL=6;BYMONTHDAY=1;UNTIL=20271231');
		expect(buildRrule({ freq: 'YEARLY', interval: 1, end: { type: 'never' } })).toBe(
			'FREQ=YEARLY'
		);
	});

	it('omits BYDAY when no weekday is selected', () => {
		expect(buildRrule({ freq: 'WEEKLY', interval: 1, byweekday: [], end: { type: 'never' } })).toBe(
			'FREQ=WEEKLY'
		);
	});
});

describe('parseRrule', () => {
	it('round-trips everything the builder produces', () => {
		const cases: Recurrence[] = [
			{ freq: 'DAILY', interval: 1, end: { type: 'never' } },
			{ freq: 'DAILY', interval: 2, end: { type: 'count', count: 10 } },
			{ freq: 'WEEKLY', interval: 1, byweekday: ['MO', 'WE', 'FR'], end: { type: 'never' } },
			{ freq: 'WEEKLY', interval: 3, byweekday: ['SA'], end: { type: 'until', date: '2027-06-30' } },
			{ freq: 'MONTHLY', interval: 1, bymonthday: 31, end: { type: 'never' } },
			{ freq: 'YEARLY', interval: 1, end: { type: 'never' } },
			{ freq: 'YEARLY', interval: 2, end: { type: 'count', count: 3 } }
		];

		for (const recurrence of cases) {
			expect(parseRrule(buildRrule(recurrence))).toEqual(recurrence);
		}
	});

	it('returns null for empty or unsupported rules', () => {
		expect(parseRrule('')).toBeNull();
		expect(parseRrule(null)).toBeNull();
		expect(parseRrule('FREQ=HOURLY')).toBeNull();
		expect(parseRrule('INTERVAL=2')).toBeNull();
		expect(parseRrule('FREQ=WEEKLY;INTERVAL=zero')).toBeNull();
	});

	it('accepts the RRULE prefix and extra RFC parts', () => {
		expect(parseRrule('RRULE:FREQ=WEEKLY;BYDAY=MO;WKST=MO')).toEqual({
			freq: 'WEEKLY',
			interval: 1,
			byweekday: ['MO'],
			end: { type: 'never' }
		});
	});
});

describe('humanize', () => {
	it('renders pt-BR phrases', () => {
		expect(humanize('FREQ=DAILY')).toBe('todo dia');
		expect(humanize('FREQ=DAILY;INTERVAL=2')).toBe('a cada 2 dias');
		expect(humanize('FREQ=WEEKLY;BYDAY=TU,TH')).toBe('toda terça e quinta');
		expect(humanize('FREQ=WEEKLY;BYDAY=MO')).toBe('toda segunda');
		expect(humanize('FREQ=WEEKLY;INTERVAL=2;BYDAY=MO')).toBe('a cada 2 semanas: segunda');
		expect(humanize('FREQ=WEEKLY;INTERVAL=2')).toBe('a cada 2 semanas');
		expect(humanize('FREQ=WEEKLY;BYDAY=SA,SU')).toBe('todo sábado e domingo');
		expect(humanize('FREQ=WEEKLY;BYDAY=MO,SA')).toBe('toda semana: segunda e sábado');
		expect(humanize('FREQ=MONTHLY;BYMONTHDAY=1')).toBe('todo dia 1 do mês');
		expect(humanize('FREQ=MONTHLY;INTERVAL=6;BYMONTHDAY=10')).toBe(
			'a cada 6 meses, dia 10'
		);
		expect(humanize('FREQ=YEARLY')).toBe('todo ano');
		expect(humanize('FREQ=YEARLY;INTERVAL=2')).toBe('a cada 2 anos');
	});

	it('renders the end condition', () => {
		expect(humanize('FREQ=WEEKLY;BYDAY=MO;UNTIL=20271231')).toBe(
			'toda segunda, até 31/12/2027'
		);
		expect(humanize('FREQ=DAILY;COUNT=1')).toBe('todo dia, 1 vez');
		expect(humanize('FREQ=DAILY;COUNT=10')).toBe('todo dia, 10 vezes');
	});

	it('handles the one-off case', () => {
		expect(humanize('')).toBe('não repete');
		expect(humanize(null)).toBe('não repete');
		expect(humanize(undefined)).toBe('não repete');
	});
});

describe('weekdayOf', () => {
	it('maps a date to its RRULE weekday', () => {
		expect(weekdayOf('2026-11-30')).toBe('MO');
		expect(weekdayOf('2026-11-29')).toBe('SU');
		expect(weekdayOf('2026-12-05')).toBe('SA');
	});
});
