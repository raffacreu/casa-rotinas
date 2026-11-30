import { getMe } from './api/auth';
import type { Session } from './api/types';

/**
 * SessionState is the single source of truth for who is logged in. It is a
 * runes class, not a store (AGENTS.md §7).
 */
class SessionState {
	current = $state<Session | null>(null);
	loading = $state(true);

	async load(): Promise<void> {
		this.loading = true;
		try {
			this.current = await getMe();
		} catch {
			this.current = null;
		} finally {
			this.loading = false;
		}
	}

	set(next: Session | null): void {
		this.current = next;
	}

	clear(): void {
		this.current = null;
	}
}

export const session = new SessionState();