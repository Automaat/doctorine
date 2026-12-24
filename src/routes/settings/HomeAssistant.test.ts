import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import { homeAssistant, type Connection } from '$lib/homeAssistant';
import { stubDialogs } from '$lib/testDialogs';
import HomeAssistant from './HomeAssistant.svelte';

vi.mock('$lib/apiClient', () => ({
	api: { get: vi.fn(), post: vi.fn(), patch: vi.fn(), del: vi.fn() }
}));

const connection: Connection = {
	available: true,
	connected: true,
	saved: true,
	room_id: 'east',
	rooms: ['east', 'west'],
	today: '2026-03-30',
	timezone: 'Europe/Warsaw',
	health: { state: 'missing', checked_at: '2026-03-30T06:00:00Z' }
};

beforeAll(stubDialogs);
afterEach(() => {
	cleanup();
	vi.resetAllMocks();
});

describe('Home Assistant settings', () => {
	it('requires explicit selection and does not sync on connection', async () => {
		vi.mocked(api.get)
			.mockResolvedValueOnce({
				...connection,
				connected: false,
				saved: false,
				room_id: '',
				health: null
			})
			.mockResolvedValueOnce(connection)
			.mockResolvedValueOnce([]);
		render(HomeAssistant);
		const connect = await screen.findByRole('button', { name: 'Connect' });
		expect((connect as HTMLButtonElement).disabled).toBe(true);
		await fireEvent.change(screen.getByLabelText('Sleeping room'), { target: { value: 'east' } });
		await fireEvent.click(connect);
		await screen.findByText('Sync history');
		expect(api.post).toHaveBeenCalledExactlyOnceWith(homeAssistant + '/connect', {
			room_id: 'east'
		});
	});
	it('shows local dates, fallback, partial coverage and missing data', async () => {
		const night = {
			day: '2026-03-29',
			room_id: 'east',
			start: '2026-03-28T22:00:00+01:00',
			end: '2026-03-29T07:00:00+02:00',
			duration_seconds: 28800,
			covered_seconds: 7200,
			average_ppm: 654.3,
			peak_ppm: 812,
			fallback: true
		};
		vi.mocked(api.get)
			.mockResolvedValueOnce(connection)
			.mockResolvedValueOnce([
				night,
				{
					...night,
					day: '2026-03-30',
					fallback: false,
					covered_seconds: 0,
					average_ppm: null,
					peak_ppm: null
				}
			]);
		render(HomeAssistant);
		await screen.findByText(/Average 654 ppm/);
		expect(api.get).toHaveBeenCalledWith(homeAssistant + '/nights', {
			query: { from: '2026-03-24', to: '2026-03-30' },
			fetch: undefined
		});
		screen.getByText(/Readings for 25% of the night, 2 h/);
		screen.getByText(/Assumed hours 22:00–07:00/);
		screen.getByText(/Peak 812 ppm/);
		screen.getByText(/Sleep hours/);
		screen.getByText(/Some readings are missing/);
		screen.getByText('No coverage');
	});
	it('keeps disconnect and confirmed removal separate', async () => {
		vi.mocked(api.get)
			.mockResolvedValueOnce(connection)
			.mockResolvedValueOnce([])
			.mockResolvedValueOnce({ ...connection, connected: false })
			.mockResolvedValueOnce([])
			.mockResolvedValueOnce({ ...connection, connected: false, saved: false, room_id: '' });
		render(HomeAssistant);
		await fireEvent.click(await screen.findByText('Disconnect'));
		await screen.findByText('Reconnect');
		expect(api.post).toHaveBeenCalledWith(homeAssistant + '/disconnect');
		await fireEvent.click(screen.getByText('Remove imported data'));
		expect(api.del).not.toHaveBeenCalled();
		await fireEvent.click(screen.getByText('Remove data'));
		await waitFor(() => expect(api.del).toHaveBeenCalledWith(homeAssistant));
		await screen.findByText('Connect');
	});
	it('changes the sleeping room from a chosen night on', async () => {
		vi.mocked(api.get).mockImplementation(async (path) =>
			path === homeAssistant ? connection : []
		);
		render(HomeAssistant);
		await fireEvent.click(await screen.findByText('Change the room'));
		await fireEvent.change(screen.getByLabelText('Sleeping room'), { target: { value: 'west' } });
		await fireEvent.input(screen.getByLabelText('From wake date'), {
			target: { value: '2026-03-20' }
		});
		await fireEvent.click(screen.getByText('Save room'));
		await waitFor(() =>
			expect(api.patch).toHaveBeenCalledExactlyOnceWith(homeAssistant + '/room', {
				room_id: 'west',
				day: '2026-03-20'
			})
		);
	});
});
