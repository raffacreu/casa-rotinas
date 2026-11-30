import { api } from './client';
import type { Category, MemberRef, SubjectRef } from './tasks';

export type OccurrenceStatus = 'pending' | 'done' | 'skipped';

export type Bucket = 'today' | 'overdue' | 'upcoming';

export type OccurrenceTask = {
	id: string;
	title: string;
	category: Category;
	dueTime: string | null;
	assignee: MemberRef | null;
	subject: SubjectRef | null;
};

export type Occurrence = {
	id: string;
	taskId: string;
	dueOn: string;
	status: OccurrenceStatus;
	completedBy: MemberRef | null;
	completedAt: string | null;
	note: string;
	task: OccurrenceTask;
	daysOverdue: number;
};

type RawMember = { id: string; display_name: string } | null;
type RawSubject = { id: string; name: string } | null;

type RawOccurrence = {
	id: string;
	task_id: string;
	due_on: string;
	status: string;
	completed_by: RawMember;
	completed_at: string | null;
	note: string;
	task: {
		id: string;
		title: string;
		category: string;
		due_time: string | null;
		assignee: RawMember;
		subject: RawSubject;
	};
	days_overdue: number;
};

type RawOccurrenceList = {
	items: RawOccurrence[];
	next_cursor: string | null;
};

const CATEGORIES: Category[] = ['chore', 'maintenance', 'health', 'other'];
const STATUSES: OccurrenceStatus[] = ['pending', 'done', 'skipped'];

function toCategory(value: string): Category {
	return CATEGORIES.includes(value as Category) ? (value as Category) : 'other';
}

function toStatus(value: string): OccurrenceStatus {
	return STATUSES.includes(value as OccurrenceStatus)
		? (value as OccurrenceStatus)
		: 'pending';
}

function toMember(raw: RawMember): MemberRef | null {
	return raw ? { id: raw.id, displayName: raw.display_name } : null;
}

function toOccurrence(raw: RawOccurrence): Occurrence {
	return {
		id: raw.id,
		taskId: raw.task_id,
		dueOn: raw.due_on,
		status: toStatus(raw.status),
		completedBy: toMember(raw.completed_by),
		completedAt: raw.completed_at,
		note: raw.note,
		task: {
			id: raw.task.id,
			title: raw.task.title,
			category: toCategory(raw.task.category),
			dueTime: raw.task.due_time,
			assignee: toMember(raw.task.assignee),
			subject: raw.task.subject
				? { id: raw.task.subject.id, name: raw.task.subject.name }
				: null
		},
		daysOverdue: raw.days_overdue
	};
}

export type OccurrenceFilters = {
	bucket?: Bucket;
	from?: string;
	to?: string;
	status?: OccurrenceStatus;
};

function buildQuery(filters: OccurrenceFilters): string {
	const query = new URLSearchParams();
	if (filters.bucket) query.set('bucket', filters.bucket);
	if (filters.from) query.set('from', filters.from);
	if (filters.to) query.set('to', filters.to);
	if (filters.status) query.set('status', filters.status);
	return query.size > 0 ? `?${query.toString()}` : '';
}

export async function listOccurrences(filters: OccurrenceFilters = {}): Promise<Occurrence[]> {
	const body = await api<RawOccurrenceList>(`/occurrences${buildQuery(filters)}`);
	return body.items.map(toOccurrence);
}

export async function listTaskOccurrences(
	taskId: string,
	filters: OccurrenceFilters = {}
): Promise<Occurrence[]> {
	const body = await api<RawOccurrenceList>(
		`/tasks/${encodeURIComponent(taskId)}/occurrences${buildQuery(filters)}`
	);
	return body.items.map(toOccurrence);
}

export async function completeOccurrence(id: string, note = ''): Promise<Occurrence> {
	const raw = await api<RawOccurrence>(`/occurrences/${encodeURIComponent(id)}/complete`, {
		method: 'POST',
		body: JSON.stringify({ note })
	});
	return toOccurrence(raw);
}

export async function skipOccurrence(id: string, note: string): Promise<Occurrence> {
	const raw = await api<RawOccurrence>(`/occurrences/${encodeURIComponent(id)}/skip`, {
		method: 'POST',
		body: JSON.stringify({ note })
	});
	return toOccurrence(raw);
}

export async function reopenOccurrence(id: string): Promise<Occurrence> {
	const raw = await api<RawOccurrence>(`/occurrences/${encodeURIComponent(id)}/reopen`, {
		method: 'POST'
	});
	return toOccurrence(raw);
}
