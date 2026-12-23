import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import Journal from './Journal.svelte';
import OutdoorContext from './OutdoorContext.svelte';

vi.mock('$lib/apiClient', () => ({
	api: { get: vi.fn(), post: vi.fn() },
	ApiError: class extends Error {}
}));
afterEach(() => {
	cleanup();
	vi.resetAllMocks();
});

const weather = { source: 'open_meteo', purpose: 'weather', revision: 3, granted: true };
const air = { source: 'open_meteo', purpose: 'air', revision: 0, granted: false };
const day = '2026-03-01';
const response = {
	areas: [
		{ id: 'sample', token: 'choice', first: '2026-02-24', last: '2026-03-02', supported: true }
	],
	states: [
		{
			purpose: 'weather',
			area: '',
			settings_revision: 2,
			day_revision: 4,
			summary: {
				day,
				hours: 23,
				readings: [
					{ name: 'cloud_cover', unit: '%', value: 0, samples: 23, quality: 'complete' },
					{
						name: 'sunshine_duration',
						unit: 's',
						value: null,
						samples: 0,
						quality: 'unavailable',
						reason: 'unaligned_interval'
					},
					{ name: 'surface_pressure', unit: 'hPa', value: null, samples: 0, quality: 'unavailable' }
				]
			}
		},
		{ purpose: 'air', area: '', settings_revision: 0, day_revision: 0 }
	]
};
it('describes the disclosure before either grant and leaves unused sources idle', async () => {
	vi.mocked(api.get).mockImplementation(async (path) =>
		path === '/api/consents' ? [air, { ...weather, granted: false, revision: 0 }] : []
	);
	render(Journal, { account: 7 });
	await screen.findByText(/Open-Meteo receives/);
	expect(screen.getAllByRole('button', { name: /Grant Open-Meteo/ })).toHaveLength(2);
	expect(api.get).toHaveBeenCalledTimes(2);
	expect(api.post).not.toHaveBeenCalled();
});
it.each([
	['start', 'Enable daily refresh for sample'],
	['refresh', 'Refresh this day']
])('requires explicit selection for %s and scopes it to weather', async (action, label) => {
	vi.mocked(api.get).mockResolvedValue(response);
	vi.mocked(api.post).mockResolvedValue(response);
	render(OutdoorContext, { day, account: 7, consents: [weather, air] });
	await screen.findByText(/0 % · complete/);
	screen.getByText(/hourly intervals cross local midnight/);
	screen.getByText(/Unavailable.*0\/23/);
	expect(screen.getAllByRole('combobox')).toHaveLength(1);
	expect(screen.queryByRole('button', { name: label })).toBeNull();
	await fireEvent.change(screen.getByRole('combobox'), { target: { value: 'choice' } });
	expect(api.post).not.toHaveBeenCalled();
	await fireEvent.click(screen.getByRole('button', { name: label }));
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal/outdoors', {
		account_id: 7,
		day,
		purpose: 'weather',
		action,
		selection: 'choice',
		grant_revision: 3,
		settings_revision: 2,
		day_revision: 4
	});
});
