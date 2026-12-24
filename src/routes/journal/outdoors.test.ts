import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { toast } from '@smykla-skalski/sui';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import Journal from './Journal.svelte';
import OutdoorContext from './OutdoorContext.svelte';
import { stubDialogs } from '$lib/testDialogs';

vi.mock('$lib/apiClient', () => ({
	api: { get: vi.fn(), post: vi.fn() },
	ApiError: class extends Error {}
}));
vi.mock('@smykla-skalski/sui', async (original) => ({
	...(await original<typeof import('@smykla-skalski/sui')>()),
	toast: vi.fn()
}));
beforeEach(stubDialogs);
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
			area_code: 'sample',
			retired: false,
			no_coverage: false,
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
it('leaves unused sources idle', async () => {
	vi.mocked(api.get).mockImplementation(async (path) =>
		path === '/api/consents' ? [air, { ...weather, granted: false, revision: 0 }] : []
	);
	render(Journal, { account: 7 });
	await screen.findByText('The journal is off');
	expect(screen.queryByText('Weather and air')).toBeNull();
	expect(api.get).toHaveBeenCalledTimes(2);
	expect(api.post).not.toHaveBeenCalled();
});
const fact = (label: string) => screen.getByText(label).nextElementSibling?.textContent?.trim();
it.each([
	['start', 'Refresh daily'],
	['refresh', 'Refresh this day']
])('requires explicit selection for %s and scopes it to weather', async (action, label) => {
	vi.mocked(api.get).mockResolvedValue(response);
	vi.mocked(api.post).mockResolvedValue(response);
	render(OutdoorContext, { day, account: 7, consents: [weather, air] });
	await screen.findByText('Clouds');
	expect(fact('Clouds')).toBe('0 %');
	expect(fact('Sunshine')).toMatch(/hours cross midnight/);
	expect(fact('Pressure')).toBe('no data');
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

it.each([
	['other', false],
	['sample', true]
] as const)(
	'keeps the original source after empty refresh with schedule %s',
	async (area, retired) => {
		const saved = { ...response.states[0], area, retired, fetched_at: '2026-03-02T00:01:00Z' };
		const missing = { ...response, states: [{ ...saved, no_coverage: true }] };
		vi.mocked(api.get)
			.mockResolvedValueOnce({ ...response, states: [saved] })
			.mockResolvedValue(missing);
		vi.mocked(api.post).mockResolvedValue(missing);
		const props = { day, account: 7, consents: [weather, air] };
		const view = render(OutdoorContext, props);
		await fireEvent.change(await screen.findByRole('combobox'), { target: { value: 'choice' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Refresh this day' }));
		await waitFor(() =>
			expect(toast).toHaveBeenCalledExactlyOnceWith({ title: 'No new readings available' })
		);
		view.unmount();
		render(OutdoorContext, props);
		await screen.findByText(/these are the previous ones/);
		expect(screen.getAllByText(`Data refresh, daily · ${area}`)).toHaveLength(1);
		expect(fact('Area of this summary')).toBe('sample' + (retired ? ' (previous definition)' : ''));
		expect(fact('Retrieved')).toMatch(/2 Mar 2026/);
		expect(fact('Clouds')).toBe('0 %');
	}
);

it('distinguishes an initial empty response from an observation', async () => {
	vi.mocked(api.get).mockResolvedValue({
		...response,
		states: [{ ...response.states[0], summary: null, no_coverage: true }]
	});
	render(OutdoorContext, { day, account: 7, consents: [weather, air] });
	await screen.findByText(/No readings for this day/);
	expect(screen.queryByText('Retrieved')).toBeNull();
});

it('asks before removing a summary and marks a partly covered value', async () => {
	const [saved] = response.states;
	const reading = {
		name: 'temperature_2m',
		unit: '°C',
		value: 2.44,
		samples: 18,
		quality: 'partial'
	};
	vi.mocked(api.get).mockResolvedValue({
		...response,
		states: [{ ...saved, summary: { day, hours: 23, readings: [reading] } }]
	});
	vi.mocked(api.post).mockResolvedValue({
		...response,
		states: [{ ...saved, summary: null, withdrawn: true }]
	});
	render(OutdoorContext, { day, account: 7, consents: [weather, air] });
	await screen.findByText('Temperature');
	expect(fact('Temperature')).toBe('2.4 °C (18/23 h)');
	await fireEvent.click(screen.getByRole('button', { name: 'Remove this summary' }));
	expect(api.post).not.toHaveBeenCalled();
	await fireEvent.click(screen.getByRole('button', { name: 'Remove summary' }));
	await screen.findByText('The summary for this day was removed');
	expect(api.post).toHaveBeenCalledExactlyOnceWith(
		'/api/journal/outdoors',
		expect.objectContaining({ action: 'withdraw', purpose: 'weather', day_revision: 4 })
	);
});

it.each(['Cancel', 'Replace summary'])(
	'requires a decision before losing a saved measure · %s',
	async (decision) => {
		vi.mocked(api.get).mockResolvedValue(response);
		vi.mocked(api.post)
			.mockResolvedValueOnce({
				...response,
				replacement: { lost: ['cloud_cover'], token: 'proposal' }
			})
			.mockResolvedValueOnce(response);
		render(OutdoorContext, { day, account: 7, consents: [weather, air] });
		await fireEvent.change(await screen.findByRole('combobox'), { target: { value: 'choice' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Refresh this day' }));
		await screen.findByText(/Clouds.*cannot be undone/);
		expect(fact('Clouds')).toBe('0 %');
		await fireEvent.click(screen.getByRole('button', { name: decision }));
		if (decision === 'Cancel') {
			expect(api.post).toHaveBeenCalledTimes(1);
			return;
		}
		await waitFor(() =>
			expect(api.post).toHaveBeenLastCalledWith(
				'/api/journal/outdoors',
				expect.objectContaining({
					action: 'confirm',
					confirmation: 'proposal',
					selection: 'choice',
					day_revision: 4,
					grant_revision: 3
				})
			)
		);
	}
);
