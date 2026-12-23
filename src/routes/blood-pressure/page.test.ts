import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import type { PressureReading } from '$lib/pressure';
import Page from './+page.svelte';
import { load } from './+page';

vi.mock('$app/navigation', () => ({ invalidateAll: vi.fn() }));
vi.mock('$lib/apiClient', () => ({
	api: { get: vi.fn(), post: vi.fn(), patch: vi.fn(), del: vi.fn() },
	ApiError: class extends Error {}
}));

afterEach(() => {
	cleanup();
	vi.restoreAllMocks();
	vi.clearAllMocks();
});

const row: PressureReading = {
	source_id: 'manual',
	profile: '',
	session_id: 'overnight',
	group_id: '7',
	observed_at: '2026-10-25T01:30:00Z',
	timezone: 'Europe/Warsaw',
	day: '2026-10-25',
	systolic: 126,
	diastolic: 78,
	pulse: 67,
	device_average: false,
	included: true
};
const summary = { count: 1, days: 1, period_days: 2, mean_systolic: 126, mean_diastolic: 78 };
const data = {
	user: null,
	from: '2026-10-24',
	to: '2026-10-25',
	history: {
		readings: [
			row,
			{ ...row, source_id: 'sensor', profile: 'one', device_average: true, included: false }
		],
		sessions: [{ ...row, ...summary }],
		summary
	}
};

it('requests complete pairs for the selected range', async () => {
	const fetch = vi.fn();
	const url = new URL('https://example.test/blood-pressure?from=2026-10-24&to=2026-10-25');
	await load({ fetch, url } as unknown as Parameters<typeof load>[0]);
	expect(api.get).toHaveBeenCalledWith('/api/blood-pressure', {
		fetch,
		query: { from: data.from, to: data.to }
	});
});

it('shows coverage and separates imported device averages from editable readings', async () => {
	render(Page, { props: { data } });
	expect(screen.getByText('1 of 2 days')).toBeTruthy();
	expect(screen.getByText('Device average')).toBeTruthy();
	expect(screen.getByText('sensor / one')).toBeTruthy();
	expect(screen.getByText('Session averages')).toBeTruthy();
	await fireEvent.click(screen.getByText('Edit'));
	expect(screen.getByDisplayValue('overnight')).toBeTruthy();
	await fireEvent.input(screen.getByLabelText('Systolic (mmHg)'), { target: { value: '128' } });
	await fireEvent.input(screen.getByLabelText(/Pulse/), { target: { value: '' } });
	await fireEvent.click(screen.getByText('Save changes'));
	await waitFor(() =>
		expect(api.patch).toHaveBeenCalledWith('/api/blood-pressure/7', {
			systolic: 128,
			diastolic: 78,
			pulse: null,
			unit: 'mmHg',
			session_id: 'overnight',
			observed_at: row.observed_at,
			timezone: row.timezone
		})
	);
	expect(api.post).not.toHaveBeenCalled();
});

it('shows imported monitor provenance, offset and pulse without manual controls', () => {
	const monitor = {
		...row,
		source_id: 'fhir-monitor',
		profile: '01234567-89ab-4cde-8012-3456789abcde',
		observed_at: '2026-10-24T18:35:00Z',
		timezone: '+05:30',
		session_id: ''
	};
	render(Page, {
		props: { data: { ...data, history: { ...data.history, sessions: [], readings: [monitor] } } }
	});
	screen.getByText('FHIR monitor / ' + monitor.profile);
	screen.getByText('2026-10-25 00:05:00');
	screen.getByText('+05:30');
	screen.getByText('67 bpm');
	expect(screen.queryByText('Edit')).toBeNull();
	expect(screen.queryByText('Delete')).toBeNull();
});

it('requires both pressures and sends one manual record', async () => {
	render(Page, { props: { data } });
	await fireEvent.input(screen.getByLabelText('Systolic (mmHg)'), { target: { value: '123' } });
	await fireEvent.click(screen.getByText('Add reading'));
	expect(api.post).not.toHaveBeenCalled();
	await fireEvent.input(screen.getByLabelText('Diastolic (mmHg)'), { target: { value: '82' } });
	await fireEvent.input(screen.getByLabelText(/Time \(/), {
		target: { value: '2026-10-24T11:00' }
	});
	await fireEvent.click(screen.getByText('Add reading'));
	await waitFor(() =>
		expect(api.post).toHaveBeenCalledWith(
			'/api/blood-pressure',
			expect.objectContaining({
				systolic: 123,
				diastolic: 82,
				pulse: null,
				unit: 'mmHg',
				session_id: ''
			})
		)
	);
});

it('requires confirmation before deleting a manual pair', async () => {
	render(Page, { props: { data } });
	const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true);
	await fireEvent.click(screen.getByText('Delete'));
	expect(api.del).not.toHaveBeenCalled();
	await fireEvent.click(screen.getByText('Delete'));
	expect(confirm).toHaveBeenCalledTimes(2);
	expect(api.del).toHaveBeenCalledWith('/api/blood-pressure/7');
});

it('rejects a nonexistent local time during a correction', async () => {
	render(Page, { props: { data } });
	await fireEvent.click(screen.getByText('Edit'));
	await fireEvent.input(screen.getByLabelText(/Time \(/), {
		target: { value: '2026-03-29T02:30' }
	});
	await fireEvent.click(screen.getByText('Save changes'));
	expect(screen.getByRole('alert').textContent).toContain('valid, unambiguous');
	expect(api.patch).not.toHaveBeenCalled();
});
