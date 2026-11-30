import { describe, expect, it } from 'vitest';

import { ApiError, toApiError } from './client';

describe('toApiError', () => {
	it('maps a problem+json body to status, message and fields', () => {
		const err = toApiError(400, {
			title: 'Bad Request',
			detail: 'dados inválidos',
			errors: { email: 'e-mail inválido' }
		});

		expect(err).toBeInstanceOf(ApiError);
		expect(err.status).toBe(400);
		expect(err.message).toBe('dados inválidos');
		expect(err.fields.email).toBe('e-mail inválido');
	});

	it('falls back to the title when detail is missing', () => {
		expect(toApiError(409, { title: 'Conflict' }).message).toBe('Conflict');
	});

	it('produces a readable message for a non-JSON body', () => {
		expect(toApiError(502, null).message).toBe('Erro inesperado (502).');
		expect(toApiError(500, 'nope').message).toBe('Erro inesperado (500).');
	});

	it('always exposes an object for fields', () => {
		expect(toApiError(401, { detail: 'x' }).fields).toEqual({});
	});
});