import { afterEach, describe, expect, it, vi } from 'vitest';
import { startPolling } from './polling';

class FakeVisibilityTarget extends EventTarget {
	visibilityState: string;

	constructor(state = 'visible') {
		super();
		this.visibilityState = state;
	}
}

afterEach(() => {
	vi.useRealTimers();
});

describe('startPolling', () => {
	it('refetches every 15s while visible', async () => {
		vi.useFakeTimers();
		const win = new EventTarget();
		const doc = new FakeVisibilityTarget();
		const load = vi.fn();

		const stop = startPolling(load, { window: win, document: doc });

		await vi.advanceTimersByTimeAsync(15_000);
		expect(load).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(30_000);
		expect(load).toHaveBeenCalledTimes(3);

		stop();
	});

	it('refetches on focus and on visibilitychange', async () => {
		const win = new EventTarget();
		const doc = new FakeVisibilityTarget();
		const load = vi.fn();

		const stop = startPolling(load, { window: win, document: doc });

		win.dispatchEvent(new Event('focus'));
		expect(load).toHaveBeenCalledTimes(1);

		await Promise.resolve();
		doc.dispatchEvent(new Event('visibilitychange'));
		expect(load).toHaveBeenCalledTimes(2);

		stop();
	});

	it('stops the interval while the tab is hidden', async () => {
		vi.useFakeTimers();
		const win = new EventTarget();
		const doc = new FakeVisibilityTarget('hidden');
		const load = vi.fn();

		const stop = startPolling(load, { window: win, document: doc });

		await vi.advanceTimersByTimeAsync(60_000);
		expect(load).not.toHaveBeenCalled();

		doc.visibilityState = 'visible';
		doc.dispatchEvent(new Event('visibilitychange'));
		expect(load).toHaveBeenCalledTimes(1);

		await vi.advanceTimersByTimeAsync(15_000);
		expect(load).toHaveBeenCalledTimes(2);

		stop();
	});

	it('clears the interval and listeners on stop', async () => {
		vi.useFakeTimers();
		const win = new EventTarget();
		const doc = new FakeVisibilityTarget();
		const load = vi.fn();

		const stop = startPolling(load, { window: win, document: doc });
		stop();

		await vi.advanceTimersByTimeAsync(60_000);
		expect(load).not.toHaveBeenCalled();

		win.dispatchEvent(new Event('focus'));
		doc.dispatchEvent(new Event('visibilitychange'));
		expect(load).not.toHaveBeenCalled();
	});

	it('does not overlap requests', async () => {
		vi.useFakeTimers();
		const win = new EventTarget();
		const doc = new FakeVisibilityTarget();

		let resolve: (() => void) | undefined;
		const load = vi.fn(
			() =>
				new Promise<void>((done) => {
					resolve = done;
				})
		);

		const stop = startPolling(load, { window: win, document: doc });

		await vi.advanceTimersByTimeAsync(15_000);
		expect(load).toHaveBeenCalledTimes(1);

		await vi.advanceTimersByTimeAsync(15_000);
		expect(load).toHaveBeenCalledTimes(1);

		resolve?.();
		await vi.advanceTimersByTimeAsync(0);
		await vi.advanceTimersByTimeAsync(15_000);
		expect(load).toHaveBeenCalledTimes(2);

		stop();
	});
});
