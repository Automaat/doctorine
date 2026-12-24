import { api } from '$lib/apiClient';
import type { Day } from '$lib/supplements';

/** Reads the seven days from `from`. Calling the result drops an answer that is no longer wanted. */
export function readDays(from: string, done: (days: Day[] | null) => void): () => void {
	const controller = new AbortController();
	const settle = (days: Day[] | null) => {
		if (!controller.signal.aborted) done(days);
	};
	api
		.get<Day[]>('/api/supplements/preview', { query: { from }, signal: controller.signal })
		.then(settle)
		.catch(() => settle(null));
	return () => controller.abort();
}
