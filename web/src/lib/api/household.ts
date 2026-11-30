import { api } from './client';
import type { Household } from './types';

export type Member = {
	id: string;
	display_name: string;
	email: string;
	role: 'owner' | 'member';
	joined_at: string;
};

export type HouseholdPayload = {
	household: Household;
	members: Member[];
};

export const getHousehold = () => api<HouseholdPayload>('/household');

export const updateHousehold = (input: { name?: string; timezone?: string }) =>
	api<Household>('/household', {
		method: 'PATCH',
		body: JSON.stringify(input)
	});