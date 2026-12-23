import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import Timeline from './Timeline.svelte';
import { clockText, shiftDay } from './timeline';

vi.mock('$lib/apiClient', () => ({
	api: { get: vi.fn(), post: vi.fn() },
	ApiError: class extends Error {}
}));
afterEach(() => {
	cleanup();
	vi.restoreAllMocks();
	vi.resetAllMocks();
});
const trip = {
	source: 'doctorine',
	client_id: 'trip',
	revision: 2,
	kind: 'context',
	context: 'travel',
	confirmed: true,
	observed_at: '2026-02-01T22:34:12.123456+05:45',
	ended_at: '2026-02-03T08:40:00-03:30',
	day: '2026-02-01'
};
function setup(granted = true, periods: (typeof trip)[] = []) {
	vi.mocked(api.get).mockImplementation(async (path) =>
		path === '/api/consents'
			? [{ source: 'doctorine', purpose: 'journal', granted }]
			: {
					periods,
					days: [
						{
							day: '2026-02-04',
							clock_status: 'stale',
							after_return: periods.length ? [1] : null,
							labels: ['home'],
							conflicts: ['presence'],
							signals: [{ source: 'summary', label: 'away', as_of: '2026-02-04' }],
							readings: [
								{
									source_id: 'watch',
									profile: 'a',
									metric: 'sleep',
									definition: 'total',
									value: 400,
									unit: 'min',
									quality: 'measured',
									original_day: '2026-02-03',
									alignment: 'device'
								}
							],
							ratings: [
								{ source: 'doctorine', observed_at: '2026-02-04T08:00:00Z', mood: 3, energy: 4 }
							]
						}
					]
				}
	);
	render(Timeline, { account: 1, initial: '2026-02-01' });
}
it('requires confirmation even when reviewing a correction and retains offsets and precision', async () => {
	setup(true, [trip]);
	const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true);
	await fireEvent.click(await screen.findByText('Correct'));
	expect(screen.getByText(/Day 1 after return/)).toBeTruthy();
	expect(screen.getByText(/Stale · previous day/)).toBeTruthy();
	expect(screen.getByText(/source 2026-02-03/)).toBeTruthy();
	expect(screen.getByText(/Mood 3\/5/)).toBeTruthy();
	expect(screen.getByText('Sleep').textContent).toContain('1/1');
	expect(screen.getByText('HRV').textContent).toContain('0/1');
	await fireEvent.input(screen.getByLabelText(/Return date/), { target: { value: '2026-02-04' } });
	await fireEvent.click(screen.getByText('Review trip'));
	expect(confirm).toHaveBeenCalledOnce();
	expect(api.post).not.toHaveBeenCalled();
	await fireEvent.click(screen.getByText('Review trip'));
	await waitFor(() =>
		expect(api.post).toHaveBeenCalledWith('/api/journal', {
			account_id: 1,
			entry: { ...trip, day: undefined, revision: 3, ended_at: '2026-02-04T08:40:00-03:30' }
		})
	);
});
it('keeps overlapping signals separate and saves a manual label without an inferred trip', async () => {
	setup();
	await fireEvent.click(await screen.findByText('Add period'));
	expect(screen.getByText(/Conflicting evidence · presence/)).toBeTruthy();
	expect(screen.getByText(/suggests away/)).toBeTruthy();
	await fireEvent.change(screen.getByLabelText('Manual label'), { target: { value: 'leave' } });
	await fireEvent.click(screen.getByText('Save period'));
	await waitFor(() =>
		expect(api.post).toHaveBeenCalledWith('/api/journal', {
			account_id: 1,
			entry: expect.objectContaining({
				kind: 'context',
				context: 'leave',
				confirmed: undefined,
				revision: 1
			})
		})
	);
});
it('allows withdrawal after revocation while blocking new periods', async () => {
	setup(false, [trip]);
	vi.spyOn(window, 'confirm').mockReturnValue(true);
	await screen.findByText(/Grant Doctorine/);
	expect(screen.queryByText('Add period')).toBeNull();
	expect((screen.getByText('Correct').closest('button') as HTMLButtonElement).disabled).toBe(true);
	await fireEvent.click(screen.getByText('Withdraw'));
	expect(api.post).toHaveBeenCalledWith('/api/journal', {
		account_id: 1,
		entry: { source: 'doctorine', client_id: 'trip', revision: 3, withdrawn: true }
	});
});
it('does not present a failed load as empty data', async () => {
	vi.mocked(api.get).mockRejectedValueOnce(new Error());
	render(Timeline, { account: 1 });
	expect(await screen.findByText(/Timeline unavailable/)).toBeTruthy();
	expect(screen.queryByText('Add period')).toBeNull();
});
it('formats each clock independently across local midnight and calendar changes', () => {
	expect(shiftDay('2026-12-31', 1)).toBe('2027-01-01');
	expect(shiftDay('2026-02-30', 1)).toBe('');
	expect(clockText('2026-01-01T23:30:00Z', 345, 'device')).toBe(
		'2026-01-02 05:15:00 UTC+05:45 · device'
	);
	expect(clockText('2026-01-01T01:00:00Z', -210, 'profile')).toContain(
		'2025-12-31 21:30:00 UTC-03:30'
	);
	expect(clockText('2026-01-01T01:00:00Z', 0, 'device')).toContain('UTC+00:00');
	expect(clockText('2026-01-01T01:00:00Z', null, 'unknown')).toContain('unknown offset');
});
