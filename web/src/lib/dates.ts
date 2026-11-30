/**
 * Calendar-date helpers. Dates are `YYYY-MM-DD` strings everywhere in the UI
 * (AGENTS.md R4/R13) — never a Date object, never `toISOString()` arithmetic.
 * "Today" is always resolved in the household timezone.
 */

const ISO_DATE = /^\d{4}-\d{2}-\d{2}$/;

/** isValidDate reports whether value looks like a calendar date. */
export function isValidDate(value: string): boolean {
	if (!ISO_DATE.test(value)) {
		return false;
	}
	const { year, month, day } = split(value);
	const probe = new Date(Date.UTC(year, month - 1, day));
	return (
		probe.getUTCFullYear() === year &&
		probe.getUTCMonth() === month - 1 &&
		probe.getUTCDate() === day
	);
}

/** todayIn returns the calendar date of `now` in the given timezone. */
export function todayIn(timezone: string, now: Date = new Date()): string {
	const parts = new Intl.DateTimeFormat('en-US', {
		timeZone: timezone,
		year: 'numeric',
		month: '2-digit',
		day: '2-digit'
	}).formatToParts(now);

	const pick = (type: 'year' | 'month' | 'day') =>
		parts.find((part) => part.type === type)?.value ?? '';

	return `${pick('year')}-${pick('month')}-${pick('day')}`;
}

/** addDays shifts a calendar date by whole days. */
export function addDays(date: string, days: number): string {
	const { year, month, day } = split(date);
	const base = new Date(Date.UTC(year, month - 1, day));
	base.setUTCDate(base.getUTCDate() + days);
	return toIso(base);
}

/** diffDays counts calendar days from `from` to `to` (negative when in the past). */
export function diffDays(from: string, to: string): number {
	const start = toUtc(from);
	const end = toUtc(to);
	return Math.round((end.getTime() - start.getTime()) / 86_400_000);
}

/** weekdayIndex returns 0 for Sunday .. 6 for Saturday. */
export function weekdayIndex(date: string): number {
	return toUtc(date).getUTCDay();
}

/** formatShort renders `30/11`. */
export function formatShort(date: string, locale = 'pt-BR'): string {
	return new Intl.DateTimeFormat(locale, {
		day: '2-digit',
		month: '2-digit',
		timeZone: 'UTC'
	}).format(toUtc(date));
}

/** formatNumeric renders `30/11/2026`. */
export function formatNumeric(date: string, locale = 'pt-BR'): string {
	return new Intl.DateTimeFormat(locale, {
		day: '2-digit',
		month: '2-digit',
		year: 'numeric',
		timeZone: 'UTC'
	}).format(toUtc(date));
}

/** formatLong renders `segunda-feira, 30 de novembro`. */
export function formatLong(date: string, locale = 'pt-BR'): string {
	return new Intl.DateTimeFormat(locale, {
		weekday: 'long',
		day: 'numeric',
		month: 'long',
		timeZone: 'UTC'
	}).format(toUtc(date));
}

/** formatWeekday renders `seg.`. */
export function formatWeekday(date: string, locale = 'pt-BR'): string {
	return new Intl.DateTimeFormat(locale, {
		weekday: 'short',
		timeZone: 'UTC'
	}).format(toUtc(date));
}

function split(date: string): { year: number; month: number; day: number } {
	const [year, month, day] = date.split('-').map(Number);
	return { year, month, day };
}

function toUtc(date: string): Date {
	const { year, month, day } = split(date);
	return new Date(Date.UTC(year, month - 1, day));
}

function toIso(date: Date): string {
	const year = String(date.getUTCFullYear()).padStart(4, '0');
	const month = String(date.getUTCMonth() + 1).padStart(2, '0');
	const day = String(date.getUTCDate()).padStart(2, '0');
	return `${year}-${month}-${day}`;
}
