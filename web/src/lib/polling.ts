/**
 * Polling refresh for pages shared by two phones (M2-shopping.md).
 *
 * It refetches when the tab becomes visible again, when the window regains
 * focus, and every `intervalMs` while the tab stays visible. Only one request
 * is in flight at a time and the interval is always cleared on stop.
 */

type ListenerTarget = {
	addEventListener(type: string, listener: () => void): void;
	removeEventListener(type: string, listener: () => void): void;
};

type VisibilityTarget = ListenerTarget & { visibilityState?: string };

export type PollOptions = {
	intervalMs?: number;
	window?: ListenerTarget;
	document?: VisibilityTarget;
	isVisible?: () => boolean;
};

export function startPolling(
	load: () => void | Promise<void>,
	options: PollOptions = {}
): () => void {
	const intervalMs = options.intervalMs ?? 15_000;
	const win = options.window ?? (typeof window === 'undefined' ? undefined : window);
	const doc = options.document ?? (typeof document === 'undefined' ? undefined : document);
	const isVisible =
		options.isVisible ?? (() => (doc?.visibilityState ?? 'visible') === 'visible');

	let timer: ReturnType<typeof setInterval> | null = null;
	let inFlight = false;
	let stopped = false;

	async function run(): Promise<void> {
		if (stopped || inFlight || !isVisible()) {
			return;
		}
		inFlight = true;
		try {
			await load();
		} catch {
			// The page renders its own error state; polling must keep going.
		} finally {
			inFlight = false;
		}
	}

	function syncTimer(): void {
		if (stopped) {
			return;
		}
		if (isVisible()) {
			if (timer === null) {
				timer = setInterval(run, intervalMs);
			}
		} else if (timer !== null) {
			clearInterval(timer);
			timer = null;
		}
	}

	function onFocus(): void {
		syncTimer();
		void run();
	}

	function onVisibilityChange(): void {
		syncTimer();
		if (isVisible()) {
			void run();
		}
	}

	win?.addEventListener('focus', onFocus);
	doc?.addEventListener('visibilitychange', onVisibilityChange);
	syncTimer();

	return () => {
		stopped = true;
		win?.removeEventListener('focus', onFocus);
		doc?.removeEventListener('visibilitychange', onVisibilityChange);
		if (timer !== null) {
			clearInterval(timer);
			timer = null;
		}
	};
}
