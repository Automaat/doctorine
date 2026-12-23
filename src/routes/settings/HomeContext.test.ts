import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import HomeContext from './HomeContext.svelte';

vi.mock('$lib/apiClient', () => ({ api: { get: vi.fn(), post: vi.fn() } }));
const props = { today: '2026-01-03', timezone: 'UTC' };
const missing = {
	covered_seconds: 0,
	gap_seconds: 600,
	home_seconds: 0,
	away_seconds: 0,
	transitions: 0,
	average: null
};
const presence = {
	series_id: 1,
	purpose: 'presence',
	revision: 3,
	granted: true,
	available: true,
	daily: false,
	state: 'missing',
	day: { ...missing, covered_seconds: 300, home_seconds: 180, away_seconds: 120, transitions: 1 },
	sleep: missing
};
const history = {
	account_id: 7,
	day: props.today,
	sleep_start: '2026-01-02T22:00:00Z',
	sleep_end: '2026-01-03T07:00:00Z',
	fallback: true,
	types: [
		presence,
		{
			...presence,
			purpose: 'temperature',
			granted: false,
			day: { ...missing, average: 19.5, covered_seconds: 60 }
		}
	]
};
afterEach(() => {
	cleanup();
	vi.resetAllMocks();
});

describe('Optional home context', () => {
	it('shows separate histories and only offers controls for the selected source', async () => {
		const hour = { ...missing, covered_seconds: 3600, gap_seconds: 0 };
		const a = { ...hour, home_seconds: 3600 };
		const b = { ...hour, away_seconds: 3600 };
		vi.mocked(api.get).mockResolvedValue({
			...history,
			types: [
				{ ...presence, series_id: 2, daily: true, day: b, sleep: b },
				{ ...presence, available: false, day: a, sleep: a }
			]
		});
		render(HomeContext, props);
		await screen.findByText('Presence · Source 2');
		screen.getByText('Presence · Source 1');
		expect(screen.getAllByText('Home 60 min · Away 0 min')).toHaveLength(2);
		expect(screen.getAllByText('Home 0 min · Away 60 min')).toHaveLength(2);
		expect(screen.getAllByText('Transitions 0')).toHaveLength(4);
		screen.getByText('Refresh presence');
		screen.getByText('Stop daily presence');
		screen.getByText(/Saved history/);
	});
	it('distinguishes gaps and unavailable sleep from observed time and guards each action', async () => {
		vi.mocked(api.get).mockResolvedValue(history);
		render(HomeContext, props);
		await screen.findByText('Presence unknown');
		screen.getByText('Home 3 min · Away 2 min');
		screen.getByText('Transitions 1');
		screen.getByText('5 min covered · 10 min gap');
		screen.getByText('Average 19.5 °C');
		screen.getByText('Consent off');
		expect(screen.queryByText('Refresh temperature')).toBeNull();
		expect(screen.getAllByText(/Fallback · 22:00–07:00/)).toHaveLength(2);
		expect(api.post).not.toHaveBeenCalled();
		await fireEvent.click(screen.getByText('Refresh presence'));
		await waitFor(() =>
			expect(api.post).toHaveBeenCalledWith('/api/home-assistant/context/sync', {
				account_id: 7,
				purpose: 'presence',
				revision: 3,
				daily: undefined
			})
		);
		vi.mocked(api.get).mockResolvedValue({ ...history, types: [{ ...presence, daily: true }] });
		await fireEvent.click(screen.getByText('Enable daily presence'));
		await screen.findByText('Stop daily presence');
		expect(api.post).toHaveBeenLastCalledWith('/api/home-assistant/context/schedule', {
			account_id: 7,
			purpose: 'presence',
			revision: 3,
			daily: true
		});
	});
	it('queries a local day without collecting and clears stale controls after a failure', async () => {
		vi.mocked(api.get)
			.mockResolvedValueOnce(history)
			.mockRejectedValueOnce(new Error('unavailable'));
		render(HomeContext, props);
		await screen.findByText('Refresh presence');
		await fireEvent.input(screen.getByLabelText('Local day'), { target: { value: '2026-01-01' } });
		await fireEvent.click(screen.getByText('Load day'));
		await screen.findByText(/Cannot confirm/);
		expect(api.get).toHaveBeenLastCalledWith('/api/home-assistant/context', {
			query: { day: '2026-01-01' }
		});
		expect(screen.queryByText('Refresh presence')).toBeNull();
		expect(api.post).not.toHaveBeenCalled();
	});
});
