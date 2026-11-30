import { api } from './client';

export type Category = 'chore' | 'maintenance' | 'health' | 'other';

/** CATEGORY_LABELS is the pt-BR name shown in chips and section headers. */
export const CATEGORY_LABELS: Record<Category, string> = {
	chore: 'Casa',
	maintenance: 'Manutenção',
	health: 'Saúde',
	other: 'Outro'
};

export const CATEGORY_ORDER: Category[] = ['chore', 'maintenance', 'health', 'other'];

export type MemberRef = {
	id: string;
	displayName: string;
};

export type SubjectRef = {
	id: string;
	name: string;
};

export type Task = {
	id: string;
	title: string;
	notes: string;
	category: Category;
	assignee: MemberRef | null;
	subject: SubjectRef | null;
	rrule: string | null;
	dtstart: string;
	dueTime: string | null;
	active: boolean;
	createdBy: string;
	createdAt: string;
};

export type TaskInput = {
	title?: string;
	notes?: string;
	category?: Category;
	assigneeId?: string | null;
	subjectId?: string | null;
	rrule?: string | null;
	dtstart?: string;
	dueTime?: string | null;
};

export type TaskFilters = {
	category?: Category;
	subjectId?: string;
	active?: 'true' | 'false' | 'all';
};

type RawMember = { id: string; display_name: string } | null;
type RawSubject = { id: string; name: string } | null;

type RawTask = {
	id: string;
	title: string;
	notes: string;
	category: string;
	assignee: RawMember;
	subject: RawSubject;
	rrule: string | null;
	dtstart: string;
	due_time: string | null;
	active: boolean;
	created_by: string;
	created_at: string;
};

type RawTaskList = {
	items: RawTask[];
	next_cursor: string | null;
};

const CATEGORIES: Category[] = ['chore', 'maintenance', 'health', 'other'];

function toCategory(value: string): Category {
	return CATEGORIES.includes(value as Category) ? (value as Category) : 'other';
}

function toTask(raw: RawTask): Task {
	return {
		id: raw.id,
		title: raw.title,
		notes: raw.notes,
		category: toCategory(raw.category),
		assignee: raw.assignee
			? { id: raw.assignee.id, displayName: raw.assignee.display_name }
			: null,
		subject: raw.subject ? { id: raw.subject.id, name: raw.subject.name } : null,
		rrule: raw.rrule,
		dtstart: raw.dtstart,
		dueTime: raw.due_time,
		active: raw.active,
		createdBy: raw.created_by,
		createdAt: raw.created_at
	};
}

/** toPayload maps camelCase input to the snake_case body the API expects. */
function toPayload(input: TaskInput): Record<string, unknown> {
	const payload: Record<string, unknown> = {};

	if (input.title !== undefined) payload.title = input.title;
	if (input.notes !== undefined) payload.notes = input.notes;
	if (input.category !== undefined) payload.category = input.category;
	if (input.assigneeId !== undefined) payload.assignee_id = input.assigneeId ?? '';
	if (input.subjectId !== undefined) payload.subject_id = input.subjectId ?? '';
	if (input.rrule !== undefined) payload.rrule = input.rrule ?? '';
	if (input.dtstart !== undefined) payload.dtstart = input.dtstart;
	if (input.dueTime !== undefined) payload.due_time = input.dueTime ?? '';

	return payload;
}

export async function listTasks(filters: TaskFilters = {}): Promise<Task[]> {
	const query = new URLSearchParams();
	if (filters.category) query.set('category', filters.category);
	if (filters.subjectId) query.set('subject_id', filters.subjectId);
	if (filters.active) query.set('active', filters.active);

	const suffix = query.size > 0 ? `?${query.toString()}` : '';
	const body = await api<RawTaskList>(`/tasks${suffix}`);
	return body.items.map(toTask);
}

export async function getTask(id: string): Promise<Task> {
	const raw = await api<RawTask>(`/tasks/${encodeURIComponent(id)}`);
	return toTask(raw);
}

export async function createTask(input: TaskInput): Promise<Task> {
	const raw = await api<RawTask>('/tasks', {
		method: 'POST',
		body: JSON.stringify(toPayload(input))
	});
	return toTask(raw);
}

export async function updateTask(id: string, input: TaskInput): Promise<Task> {
	const raw = await api<RawTask>(`/tasks/${encodeURIComponent(id)}`, {
		method: 'PATCH',
		body: JSON.stringify(toPayload(input))
	});
	return toTask(raw);
}

export async function deleteTask(id: string): Promise<void> {
	await api<void>(`/tasks/${encodeURIComponent(id)}`, { method: 'DELETE' });
}
