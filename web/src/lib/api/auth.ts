import { api } from './client';
import type { Session } from './types';

export type SetupPayload = {
	household_name: string;
	display_name: string;
	email: string;
	password: string;
};

export type InvitePreview = {
	household_name: string;
	email: string;
	invited_by_name: string;
	expires_at: string;
};

export type InviteCreated = {
	invite_url: string;
	email: string;
	expires_at: string;
};

export const getMe = () => api<Session>('/me');

export const setupStatus = () => api<{ needs_setup: boolean }>('/setup');

export const setup = (payload: SetupPayload) =>
	api<Session>('/setup', { method: 'POST', body: JSON.stringify(payload) });

export const login = (email: string, password: string) =>
	api<Session>('/auth/login', {
		method: 'POST',
		body: JSON.stringify({ email, password })
	});

export const logout = () => api<void>('/auth/logout', { method: 'POST' });

export const changePassword = (currentPassword: string, newPassword: string) =>
	api<void>('/auth/password', {
		method: 'POST',
		body: JSON.stringify({ current_password: currentPassword, new_password: newPassword })
	});

/** resetMemberPassword returns the generated password exactly once. */
export const resetMemberPassword = (memberId: string) =>
	api<{ email: string; password: string }>(
		`/members/${encodeURIComponent(memberId)}/password`,
		{ method: 'POST' }
	);

export const createInvite = (email: string) =>
	api<InviteCreated>('/invitations', {
		method: 'POST',
		body: JSON.stringify({ email })
	});

export const previewInvite = (token: string) =>
	api<InvitePreview>(`/invitations/${encodeURIComponent(token)}`);

export const acceptInvite = (token: string, display_name: string, password: string) =>
	api<Session>(`/invitations/${encodeURIComponent(token)}/accept`, {
		method: 'POST',
		body: JSON.stringify({ display_name, password })
	});