export type User = {
	id: string;
	email: string;
	display_name: string;
};

export type Household = {
	id: string;
	name: string;
	timezone: string;
};

export type Session = {
	user: User;
	household: Household;
	role: 'owner' | 'member';
};