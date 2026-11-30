type ProblemBody = {
	title?: string;
	status?: number;
	detail?: string;
	errors?: Record<string, string>;
};

/** ApiError carries the problem+json fields so forms can show them inline. */
export class ApiError extends Error {
	readonly status: number;
	readonly fields: Record<string, string>;

	constructor(status: number, message: string, fields: Record<string, string> = {}) {
		super(message);
		this.name = 'ApiError';
		this.status = status;
		this.fields = fields;
	}
}

/** toApiError maps a problem+json body (or anything else) to an ApiError. */
export function toApiError(status: number, body: unknown): ApiError {
	if (body && typeof body === 'object') {
		const problem = body as ProblemBody;
		const message = problem.detail ?? problem.title ?? `Erro inesperado (${status}).`;
		return new ApiError(status, message, problem.errors ?? {});
	}
	return new ApiError(status, `Erro inesperado (${status}).`);
}

const CSRF_HEADER = 'X-Requested-With';
const CSRF_VALUE = 'casa-rotinas';

/** api is the only place the frontend talks to the backend (AGENTS.md §7). */
export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
	const method = (init.method ?? 'GET').toUpperCase();
	const headers = new Headers(init.headers);

	if (init.body) {
		headers.set('Content-Type', 'application/json');
	}
	if (method !== 'GET' && method !== 'HEAD') {
		headers.set(CSRF_HEADER, CSRF_VALUE);
	}

	const response = await fetch(`/api/v1${path}`, {
		...init,
		method,
		headers,
		credentials: 'same-origin'
	});

	if (response.status === 204) {
		return undefined as T;
	}

	const text = await response.text();
	let body: unknown = null;
	if (text) {
		try {
			body = JSON.parse(text);
		} catch {
			body = null;
		}
	}

	if (!response.ok) {
		throw toApiError(response.status, body);
	}

	return body as T;
}