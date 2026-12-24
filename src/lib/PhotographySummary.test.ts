import { cleanup, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import PhotographySummary from './PhotographySummary.svelte';
import { observedPhotography, previousDay } from './photography';
import total from '../../lightroom/aggregate.json';

vi.mock('$lib/apiClient', () => ({ api: { get: vi.fn() } }));
afterEach(() => {
	cleanup();
	vi.resetAllMocks();
});
const day = total.day;
const props = { account: 7, day, granted: true };
const session = {
	source: 'doctorine',
	kind: 'hobby',
	activity: 'Photography',
	client_id: 'sample',
	revision: 1,
	observed_at: '2026-01-02T23:40:00+01:00',
	ended_at: '2026-01-03T00:10:00+01:00'
};

it('renders the Classic preview after v1 handoff and unions overlapping journal sessions', async () => {
	vi.mocked(api.get).mockImplementation(async (path) =>
		path === '/api/sync/aggregates'
			? [total]
			: [
					{
						...session,
						activity: ' Fotografia ',
						observed_at: '2026-01-03T00:05:00+01:00',
						ended_at: '2026-01-03T00:12:05+01:00'
					},
					session,
					{ ...session, activity: 'editing', ended_at: '2026-01-03T01:00:00+01:00' }
				]
	);
	render(PhotographySummary, props);
	await screen.findByText(/Partial coverage/);
	expect(screen.getByText('Captures').nextElementSibling?.textContent).toBe('3');
	expect(screen.getByText('Imports').nextElementSibling?.textContent).toBe('Unknown');
	expect(screen.getByText('Last edits').nextElementSibling?.textContent).toBe('1');
	expect(screen.getByText('Observed in Journal').nextElementSibling?.textContent).toBe(
		'12 min 5 s'
	);
	expect(screen.getByText('Inferred from captures').nextElementSibling?.textContent).toBe('1 min');
	expect(api.get).toHaveBeenCalledWith(
		'/api/sync/aggregates',
		expect.objectContaining({ query: { family: 'photography', from: day, to: day } })
	);
	expect(api.get).toHaveBeenCalledWith(
		'/api/journal',
		expect.objectContaining({ query: { history: 'false', from: '2026-01-02', to: day } })
	);
	expect(api.get).toHaveBeenCalledTimes(2);
});

it('limits observations to timed current photography entries and clips both sides of midnight', () => {
	expect(observedPhotography('2026-01-02', [session, session])).toBe(1200);
	expect(observedPhotography(day, [session])).toBe(600);
	expect(
		observedPhotography(day, [
			{ ...session, withdrawn: true },
			{ ...session, source: 'device' },
			{ ...session, kind: 'nap' },
			{ ...session, ended_at: undefined },
			{ ...session, activity: 'photography editing' },
			{ ...session, ended_at: '2026-01-03T02:00:00+02:00' }
		])
	).toBeUndefined();
	expect(
		observedPhotography(day, [
			{ ...session, observed_at: day + 'T01:55:00+01:00', ended_at: day + 'T03:05:00+02:00' }
		])
	).toBe(600);
	expect(previousDay('2024-03-01')).toBe('2024-02-29');
});

it('distinguishes observed zero from unavailable duration and retains history after revocation', async () => {
	vi.mocked(api.get)
		.mockResolvedValueOnce([{ ...total, values: { imports: 0 } }])
		.mockResolvedValueOnce([]);
	render(PhotographySummary, { ...props, granted: false });
	await screen.findByText(/access is off/);
	await screen.findByText('0');
	expect(screen.getByText('Observed').nextElementSibling?.textContent).toBe('Unknown');
	expect(screen.getByText('Inferred from captures').nextElementSibling?.textContent).toBe(
		'Unknown'
	);
});

it('hides withdrawn totals and ignores other families and days', async () => {
	vi.mocked(api.get)
		.mockResolvedValueOnce([
			{ ...total, day: '2026-01-01' },
			{ ...total, family: 'work' },
			{ ...total, withdrawn: true }
		])
		.mockResolvedValueOnce([]);
	render(PhotographySummary, props);
	await screen.findByText(/Totals withdrawn/);
	expect(screen.queryByText('Captures')).toBeNull();
});

it('keeps failures distinct from empty days and does not display raw errors', async () => {
	vi.mocked(api.get).mockRejectedValue(new Error('internal detail'));
	render(PhotographySummary, props);
	await screen.findByText(/Totals unavailable/);
	screen.getByText(/Journal sessions unavailable/);
	expect(screen.queryByText(/internal detail/)).toBeNull();
});

it('cancels the old account request and ignores its late response', async () => {
	const old = Promise.withResolvers<unknown>();
	vi.mocked(api.get).mockReturnValueOnce(old.promise).mockResolvedValue([]);
	const { rerender } = render(PhotographySummary, props);
	await waitFor(() => expect(api.get).toHaveBeenCalledTimes(2));
	const signal = vi.mocked(api.get).mock.calls[0][1]?.signal;
	await rerender({ ...props, account: 9 });
	await screen.findByText(/No totals saved/);
	expect(signal?.aborted).toBe(true);
	old.resolve([total]);
	await old.promise;
	await new Promise((resolve) => setTimeout(resolve, 0));
	expect(screen.queryByText('Captures')).toBeNull();
});
