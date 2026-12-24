import { expect, it } from 'vitest';
import type { TreatmentEvent } from '$lib/types';
import { newestFirst } from './events';

it('puts the newest event first and undated events last, without changing the input', () => {
	const event = (id: number, effective_on: string | null) =>
		({ id, effective_on }) as TreatmentEvent;
	const events = [
		event(1, '2024-02-29'),
		event(4, null),
		event(2, '2024-03-15'),
		event(3, '2024-02-29'),
		event(5, null)
	];
	expect(newestFirst(events).map(({ id }) => id)).toEqual([2, 3, 1, 5, 4]);
	expect(events[0].id).toBe(1);
});
