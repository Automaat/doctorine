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
const refreshPresence = 'Refresh, presence at home';
/** The daily switch, once it is ready and shows the server's setting. */
const daily = (checked: boolean) =>
	waitFor(() => {
		const control = screen.getByRole<HTMLInputElement>('switch', {
			name: 'Refresh daily, presence at home'
		});
		expect([control.checked, control.disabled]).toEqual([checked, false]);
		return control;
	});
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
		await screen.findByText('Presence at home, sensor 2');
		screen.getByText('Presence at home, sensor 1');
		expect(screen.getAllByText('Home 1 h, away 0 min')).toHaveLength(2);
		expect(screen.getAllByText('Home 0 min, away 1 h')).toHaveLength(2);
		expect(screen.getAllByText('0 departures and returns')).toHaveLength(4);
		screen.getByRole('button', { name: refreshPresence });
		expect(screen.getAllByRole<HTMLInputElement>('switch').map((s) => s.checked)).toEqual([true]);
		screen.getByText(/Saved history/);
	});
	it('distinguishes gaps and unavailable sleep from observed time and guards each action', async () => {
		vi.mocked(api.get).mockResolvedValue(history);
		render(HomeContext, props);
		await screen.findByText('Presence unknown');
		screen.getByText('Home 3 min, away 2 min');
		screen.getByText('1 departure or return');
		screen.getByText('5 min covered, 10 min of gaps');
		screen.getByText('Average 19.5 °C');
		screen.getByText(/^Consent off/);
		expect(screen.queryByRole('button', { name: 'Refresh, temperature' })).toBeNull();
		expect(screen.getAllByText(/Assumed night 22:00–07:00/)).toHaveLength(2);
		expect(api.post).not.toHaveBeenCalled();
		await fireEvent.click(screen.getByRole('button', { name: refreshPresence }));
		await waitFor(() =>
			expect(api.post).toHaveBeenCalledWith('/api/home-assistant/context/sync', {
				account_id: 7,
				purpose: 'presence',
				revision: 3,
				daily: undefined
			})
		);
		vi.mocked(api.get).mockResolvedValue({ ...history, types: [{ ...presence, daily: true }] });
		await fireEvent.click(await daily(false));
		await daily(true);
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
		await screen.findByRole('button', { name: refreshPresence });
		await fireEvent.input(screen.getByLabelText('Local day'), { target: { value: '2026-01-01' } });
		await fireEvent.click(screen.getByText('Load day'));
		await screen.findByText(/Cannot confirm/);
		expect(api.get).toHaveBeenLastCalledWith('/api/home-assistant/context', {
			query: { day: '2026-01-01' }
		});
		expect(screen.queryByRole('button', { name: refreshPresence })).toBeNull();
		expect(api.post).not.toHaveBeenCalled();
	});
});
