/**
 * RRULE build/parse/humanize for the recurrence builder (M1-tasks.md).
 *
 * The stored form is the RFC 5545 body without the `RRULE:` prefix, exactly what
 * `internal/tasks/rrule.go` validates: `FREQ=WEEKLY;BYDAY=TU,TH`.
 */

export type Weekday = 'MO' | 'TU' | 'WE' | 'TH' | 'FR' | 'SA' | 'SU';

export type EndCondition =
	| { type: 'never' }
	| { type: 'until'; date: string }
	| { type: 'count'; count: number };

export type Recurrence =
	| { freq: 'DAILY'; interval: number; end: EndCondition }
	| { freq: 'WEEKLY'; interval: number; byweekday: Weekday[]; end: EndCondition }
	| { freq: 'MONTHLY'; interval: number; bymonthday: number; end: EndCondition }
	| { freq: 'YEARLY'; interval: number; end: EndCondition };

export const WEEKDAYS: Weekday[] = ['MO', 'TU', 'WE', 'TH', 'FR', 'SA', 'SU'];

/** WEEKDAY_LABELS is the pt-BR short name of each weekday, Monday first. */
export const WEEKDAY_LABELS: Record<Weekday, string> = {
	MO: 'seg',
	TU: 'ter',
	WE: 'qua',
	TH: 'qui',
	FR: 'sex',
	SA: 'sáb',
	SU: 'dom'
};

const WEEKDAY_NAMES: Record<Weekday, string> = {
	MO: 'segunda',
	TU: 'terça',
	WE: 'quarta',
	TH: 'quinta',
	FR: 'sexta',
	SA: 'sábado',
	SU: 'domingo'
};

/** WEEKDAY_INDEX maps a JS `getUTCDay()` value to an RRULE weekday. */
const WEEKDAY_BY_JS_INDEX: Weekday[] = ['SU', 'MO', 'TU', 'WE', 'TH', 'FR', 'SA'];

/** weekdayOf returns the RRULE weekday of a `YYYY-MM-DD` date. */
export function weekdayOf(date: string): Weekday {
	const [year, month, day] = date.split('-').map(Number);
	const index = new Date(Date.UTC(year, month - 1, day)).getUTCDay();
	return WEEKDAY_BY_JS_INDEX[index];
}

/** buildRrule turns a Recurrence into the string the backend stores. */
export function buildRrule(recurrence: Recurrence): string {
	const parts = [`FREQ=${recurrence.freq}`];

	if (recurrence.interval > 1) {
		parts.push(`INTERVAL=${recurrence.interval}`);
	}

	if (recurrence.freq === 'WEEKLY' && recurrence.byweekday.length > 0) {
		const ordered = WEEKDAYS.filter((day) => recurrence.byweekday.includes(day));
		parts.push(`BYDAY=${ordered.join(',')}`);
	}

	if (recurrence.freq === 'MONTHLY') {
		parts.push(`BYMONTHDAY=${recurrence.bymonthday}`);
	}

	if (recurrence.end.type === 'until') {
		parts.push(`UNTIL=${recurrence.end.date.replaceAll('-', '')}`);
	}
	if (recurrence.end.type === 'count') {
		parts.push(`COUNT=${recurrence.end.count}`);
	}

	return parts.join(';');
}

/** parseRrule reads a stored rule back into the builder's model. */
export function parseRrule(value: string | null | undefined): Recurrence | null {
	if (!value) {
		return null;
	}

	const fields = new Map<string, string>();
	for (const chunk of value.replace(/^RRULE:/i, '').split(';')) {
		const [key, raw] = chunk.split('=');
		if (!key || raw === undefined) {
			return null;
		}
		fields.set(key.toUpperCase(), raw);
	}

	const freq = fields.get('FREQ');
	const interval = Number(fields.get('INTERVAL') ?? '1');
	if (!Number.isInteger(interval) || interval < 1) {
		return null;
	}

	const end = parseEnd(fields);

	switch (freq) {
		case 'DAILY':
			return { freq: 'DAILY', interval, end };
		case 'WEEKLY': {
			const raw = fields.get('BYDAY');
			const byweekday = raw
				? (raw.split(',').filter((day) => WEEKDAYS.includes(day as Weekday)) as Weekday[])
				: [];
			return { freq: 'WEEKLY', interval, byweekday, end };
		}
		case 'MONTHLY': {
			const bymonthday = Number(fields.get('BYMONTHDAY') ?? '1');
			if (!Number.isInteger(bymonthday) || bymonthday < 1 || bymonthday > 31) {
				return null;
			}
			return { freq: 'MONTHLY', interval, bymonthday, end };
		}
		case 'YEARLY':
			return { freq: 'YEARLY', interval, end };
		default:
			return null;
	}
}

function parseEnd(fields: Map<string, string>): EndCondition {
	const until = fields.get('UNTIL');
	if (until) {
		// UNTIL is stored as YYYYMMDD; tolerate a full date-time too.
		const date = until.slice(0, 8);
		return {
			type: 'until',
			date: `${date.slice(0, 4)}-${date.slice(4, 6)}-${date.slice(6, 8)}`
		};
	}

	const count = Number(fields.get('COUNT'));
	if (fields.has('COUNT') && Number.isInteger(count) && count > 0) {
		return { type: 'count', count };
	}

	return { type: 'never' };
}

/** humanize renders a stored rule in pt-BR for lists and detail screens. */
export function humanize(value: string | null | undefined): string {
	const recurrence = parseRrule(value);
	if (!recurrence) {
		return value ? value : 'não repete';
	}

	let text: string;
	switch (recurrence.freq) {
		case 'DAILY':
			text = recurrence.interval === 1 ? 'todo dia' : `a cada ${recurrence.interval} dias`;
			break;
		case 'WEEKLY':
			text = weeklyPhrase(recurrence.interval, recurrence.byweekday);
			break;
		case 'MONTHLY':
			text =
				recurrence.interval === 1
					? `todo dia ${recurrence.bymonthday} do mês`
					: `a cada ${recurrence.interval} meses, dia ${recurrence.bymonthday}`;
			break;
		case 'YEARLY':
			text = recurrence.interval === 1 ? 'todo ano' : `a cada ${recurrence.interval} anos`;
			break;
	}

	return `${text}${endPhrase(recurrence.end)}`;
}

function weeklyPhrase(interval: number, days: Weekday[]): string {
	const names = WEEKDAYS.filter((day) => days.includes(day)).map((day) => WEEKDAY_NAMES[day]);
	const list = joinNames(names);

	if (interval > 1) {
		return names.length === 0
			? `a cada ${interval} semanas`
			: `a cada ${interval} semanas: ${list}`;
	}

	if (names.length === 0) {
		return 'toda semana';
	}

	const weekendOnly = days.length > 0 && days.every((day) => day === 'SA' || day === 'SU');
	if (weekendOnly) {
		return `todo ${list}`;
	}

	// "toda segunda e quinta" is the natural form; a mixed list (a weekday plus
	// Saturday or Sunday) reads better with the explicit prefix.
	const mixed = days.some((day) => day === 'SA' || day === 'SU');
	return mixed ? `toda semana: ${list}` : `toda ${list}`;
}

function endPhrase(end: EndCondition): string {
	switch (end.type) {
		case 'until': {
			const [year, month, day] = end.date.split('-');
			return `, até ${day}/${month}/${year}`;
		}
		case 'count':
			return `, ${end.count} ${end.count === 1 ? 'vez' : 'vezes'}`;
		default:
			return '';
	}
}

function joinNames(names: string[]): string {
	if (names.length <= 1) {
		return names.join('');
	}
	return `${names.slice(0, -1).join(', ')} e ${names[names.length - 1]}`;
}
