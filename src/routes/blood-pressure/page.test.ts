import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { invalidateAll } from '$app/navigation';
import { api } from '$lib/apiClient';
import type { PressureReading } from '$lib/pressure';
import { stubDialogs } from '$lib/testDialogs';
import Page from './+page.svelte';
import { load } from './+page';

const place = vi.hoisted(() => ({ url: new URL('https://example.test/blood-pressure'), data: {} }));
vi.mock('$app/state', () => ({ page: place }));
vi.mock('$app/navigation', () => ({ invalidateAll: vi.fn(), afterNavigate: vi.fn() }));
vi.mock('$lib/apiClient', () => ({
	api: { get: vi.fn(), post: vi.fn(), patch: vi.fn(), del: vi.fn() },
	ApiError: class extends Error {}
}));

beforeEach(() => {
	place.url = new URL('https://example.test/blood-pressure');
	stubDialogs();
});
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
	today: '2026-10-25',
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

const dialog = (name: string) => screen.getByRole('dialog', { name });
const field = (name: RegExp) => screen.getByLabelText<HTMLInputElement>(name);
const press = (name: string) => fireEvent.click(screen.getByRole('button', { name }));

async function choose(name: 'Edit' | 'Delete') {
	const [menu] = screen.getAllByRole('button', { name: /^Options for the reading/ });
	await fireEvent.click(menu);
	await fireEvent.click(screen.getByRole('menuitem', { name, hidden: true }));
}

it('shows coverage and separates imported device averages from editable readings', async () => {
	render(Page, { props: { data } });
	expect(screen.getByText('Average 126/78, 1 reading, 1 of 2 days')).toBeTruthy();
	expect(screen.getByText('device average')).toBeTruthy();
	expect(screen.getByText('sensor, overnight')).toBeTruthy();
	expect(screen.getByText('Session averages')).toBeTruthy();
	expect(screen.getAllByRole('button', { name: /^Options for the reading/ })).toHaveLength(1);
	await choose('Edit');
	expect(dialog('Edit reading')).toBeTruthy();
	expect(screen.getByDisplayValue('overnight')).toBeTruthy();
	await fireEvent.input(field(/^Systolic/), { target: { value: '128' } });
	await fireEvent.input(field(/^Pulse/), { target: { value: '' } });
	await press('Save changes');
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
	screen.getByText('blood pressure monitor', { exact: true });
	const reading = screen.getByText('25 Oct 2026, 00:05').closest('li')!;
	within(reading).getByText('+05:30');
	within(reading).getByText('67 bpm');
	expect(reading.textContent).not.toContain(monitor.profile);
	expect(screen.getByText('Devices').closest('details')!.textContent).toContain(monitor.profile);
	expect(screen.queryByRole('button', { name: /^Options for the reading/ })).toBeNull();
});

it('requires both pressures and sends one manual record', async () => {
	render(Page, { props: { data } });
	await press('Add reading');
	await fireEvent.input(field(/^Systolic/), { target: { value: '123' } });
	await press('Save reading');
	expect(api.post).not.toHaveBeenCalled();
	await fireEvent.input(field(/^Diastolic/), { target: { value: '82' } });
	await fireEvent.input(field(/^Date and time/), { target: { value: '2026-10-24T11:00' } });
	await press('Save reading');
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
	expect(api.post).toHaveBeenCalledTimes(1);
});

it('closes the form once a reading is stored, even if the refresh fails', async () => {
	place.url = new URL('https://example.test/blood-pressure?add');
	vi.mocked(invalidateAll).mockRejectedValueOnce(new Error('offline'));
	render(Page, { props: { data } });
	const form = dialog('Add blood pressure') as HTMLDialogElement;
	await fireEvent.input(field(/^Systolic/), { target: { value: '123' } });
	await fireEvent.input(field(/^Diastolic/), { target: { value: '82' } });
	await press('Save reading');
	await waitFor(() => expect(form.open).toBe(false));
	expect(api.post).toHaveBeenCalledTimes(1);
});

it('keeps the form and its values when a reading could not be stored', async () => {
	vi.mocked(api.post).mockRejectedValueOnce(new TypeError('Failed to fetch'));
	render(Page, { props: { data } });
	await press('Add reading');
	await fireEvent.input(field(/^Systolic/), { target: { value: '123' } });
	await fireEvent.input(field(/^Diastolic/), { target: { value: '82' } });
	await press('Save reading');
	expect(await screen.findByText('Could not save. Try again')).toBeTruthy();
	expect(field(/^Systolic/).value).toBe('123');
	expect(invalidateAll).not.toHaveBeenCalled();
});

it('requires confirmation before deleting a manual pair', async () => {
	render(Page, { props: { data } });
	await choose('Delete');
	const question = screen.getByRole('alertdialog', { name: 'Delete this reading?' });
	expect(question.textContent).toContain('126/78 mmHg');
	await fireEvent.click(within(question).getByRole('button', { name: 'Cancel' }));
	expect(api.del).not.toHaveBeenCalled();
	await choose('Delete');
	await press('Delete reading');
	expect(api.del).toHaveBeenCalledWith('/api/blood-pressure/7');
});

it('rejects a nonexistent local time during a correction', async () => {
	render(Page, { props: { data } });
	await choose('Edit');
	await fireEvent.input(field(/^Date and time/), { target: { value: '2026-03-29T02:30' } });
	await press('Save changes');
	expect(await screen.findByText(/valid, unambiguous/)).toBeTruthy();
	expect(api.patch).not.toHaveBeenCalled();
});

it('invites a first reading and refuses a period over 31 days', async () => {
	const empty = { count: 0, days: 0, period_days: 2, mean_systolic: null, mean_diastolic: null };
	render(Page, {
		props: { data: { ...data, history: { readings: [], sessions: [], summary: empty } } }
	});
	expect(screen.getByText('No readings in this period')).toBeTruthy();
	expect(screen.getAllByRole('button', { name: 'Add reading' })).toHaveLength(2);
	const from = screen.getByLabelText<HTMLInputElement>('From');
	await fireEvent.input(from, { target: { value: '2026-09-24' } });
	expect(await fireEvent.submit(from.form!)).toBe(false);
	expect(screen.getByText('Choose a range of 1 to 31 days').getAttribute('role')).toBe('alert');
});
