import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { api } from '$lib/apiClient';
import WorkTotals from './WorkTotals.svelte';
import { describe, expect, it, afterEach, vi } from 'vitest';
import { observedStreak, workMetrics, workRange, type WorkDay } from './workTotals';

const day = '2024-03-01';
const intense: WorkDay = { day, coverage: 'partial', values: { active_seconds: 28800 } };

describe('work totals', () => {
	it('limits the read to the selected day and the preceding 30 civil days', () => {
		expect(workRange(day)).toEqual({ family: 'work', from: '2024-01-31', to: day });
		expect(workRange('0001-01-01').from).toBe('0001-01-01');
	});

	it('counts only consecutive observed days, including leap day', () => {
		const previous = { ...intense, day: '2024-02-29' };
		const older = { ...intense, day: '2024-02-28' };
		expect(observedStreak([older, intense, previous], day)).toBe(3);
		expect(observedStreak([intense, older], day)).toBe(1);
		expect(observedStreak([intense, { ...previous, withdrawn: true }, older], day)).toBe(1);
		expect(observedStreak([older], day)).toBeNull();
	});

	it('distinguishes gaps and incomplete observations from measured zero', () => {
		const short: WorkDay = { day, coverage: 'partial', values: { active_seconds: 28799 } };
		expect(observedStreak([short], day)).toBeNull();
		expect(observedStreak([{ ...short, coverage: 'complete' }], day)).toBe(0);
		expect(observedStreak([{ ...intense, withdrawn: true }], day)).toBeNull();
		expect(observedStreak([{ day, coverage: 'complete', values: {} }], day)).toBeNull();
	});

	it('keeps elapsed time on a long day and omits disabled results', () => {
		const { main, more } = workMetrics({
			day,
			values: { start_second: 0, finish_second: 90000, breaks: 0, switches: 2 }
		});
		const metrics = Object.fromEntries([...main, ...more].map((m) => [m.label, m.value]));
		expect(metrics).toEqual({ Start: '00:00', Finish: '25:00', Breaks: '0', 'App switches': '2' });
	});
});

vi.mock('$lib/apiClient', () => ({ api: { get: vi.fn() } }));

afterEach(() => {
	cleanup();
	vi.resetAllMocks();
});

it('requests only owner work history and clears previously displayed results on failure', async () => {
	vi.mocked(api.get)
		.mockResolvedValueOnce([intense])
		.mockRejectedValueOnce(new Error('offline'))
		.mockResolvedValueOnce([{ ...intense, withdrawn: true }]);
	render(WorkTotals, { day });
	await screen.findByText(/Only part of the day was recorded/);
	expect(api.get).toHaveBeenCalledWith('/api/sync/aggregates', {
		query: workRange(day),
		signal: expect.any(AbortSignal)
	});
	expect(screen.getByText('Active').nextElementSibling?.textContent?.trim()).toBe('8 h');
	const refresh = screen.getByRole('button', { name: 'Refresh work and hobbies' });
	await fireEvent.click(refresh);
	await screen.findByText('Computer totals could not load');
	expect(screen.queryByText('Active')).toBeNull();
	await fireEvent.click(refresh);
	await screen.findByText('No totals for this day');
});
