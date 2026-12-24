import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { afterEach, beforeAll, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import { stubDialogs } from '$lib/testDialogs';
import DeviceSync from './DeviceSync.svelte';

vi.mock('$lib/apiClient', () => ({ api: { get: vi.fn(), post: vi.fn() } }));

const consent = [
	{ source: 'doctorine', purpose: 'journal', revision: 3, granted: true },
	{ source: 'device', purpose: 'work', revision: 7, granted: true }
];
const dates = {
	created_at: '2026-01-01T00:00:00Z',
	expires_at: '2099-01-01T00:00:00Z',
	last_sync: null,
	revoked_at: null,
	cursor: 0
};
const grant = {
	...dates,
	id: 5,
	account_id: 1,
	scopes: { journal: 3, work: 7 },
	token: 'synthetic-key'
};
const work = 'Work and hobbies on the computer';

beforeAll(stubDialogs);
afterEach(() => {
	cleanup();
	vi.resetAllMocks();
	vi.restoreAllMocks();
});

const dialog = () => within(document.querySelector('dialog[open]') as HTMLElement);
const button = (name: string) => screen.getByRole<HTMLButtonElement>('button', { name });
const details = (heading: string) =>
	within(screen.getByRole('heading', { name: heading }).closest('li')!);

/** Reads the numbers a person copies to the device, as label and value pairs. */
function handoff() {
	return Object.fromEntries(
		[...document.querySelectorAll('dialog[open] dl > div')].map((fact) => [
			fact.querySelector('dt')!.textContent,
			fact.querySelector('dd')!.textContent.trim()
		])
	);
}

async function pair() {
	vi.mocked(api.post).mockResolvedValue(grant);
	render(DeviceSync, { account: 1, pairing: true });
	await fireEvent.click(await screen.findByLabelText('Journal entries'));
	await fireEvent.click(screen.getByLabelText(work));
	await fireEvent.click(button('Create key'));
	await screen.findByDisplayValue('synthetic-key');
	expect(api.post).toHaveBeenCalledWith('/api/sync/clients', {
		account_id: 1,
		scopes: grant.scopes
	});
}

it('keeps the approved revisions separate from changing live consent', async () => {
	vi.mocked(api.get)
		.mockResolvedValueOnce([])
		.mockResolvedValueOnce(consent)
		.mockResolvedValueOnce([grant])
		.mockResolvedValueOnce([{ ...consent[0], revision: 5 }, consent[1]]);
	await pair();
	await screen.findByText('Consent changed, pair again: Journal entries');
	expect(handoff()).toEqual({
		'Account number': '1',
		'Device number': '5',
		'Journal entries': 'consent version 3',
		[work]: 'consent version 7'
	});
	await fireEvent.click(button('Done'));
	expect(screen.queryByDisplayValue('synthetic-key')).toBeNull();
	const device = details('Device no. 5');
	device.getByText('Journal entries, consent version 3');
	device.getByText(`${work}, consent version 7`);
});

it('pairs pressure independently and keeps the approved revision when consent changes', async () => {
	const pressure = { source: 'device', purpose: 'pressure', revision: 5, granted: true };
	const client = { ...dates, id: 8, account_id: 1, scopes: { pressure: 5 } };
	vi.mocked(api.get)
		.mockResolvedValueOnce([])
		.mockResolvedValueOnce([...consent, pressure])
		.mockResolvedValueOnce([client])
		.mockResolvedValueOnce([...consent, { ...pressure, revision: 7 }]);
	vi.mocked(api.post).mockResolvedValue({ ...client, token: 'synthetic-pressure-key' });
	render(DeviceSync, { account: 1, pairing: true });
	const label = 'Blood pressure monitor';
	const checkbox = await screen.findByLabelText<HTMLInputElement>(label);
	expect(checkbox.checked).toBe(false);
	expect(button('Create key').disabled).toBe(true);
	await fireEvent.click(checkbox);
	await fireEvent.click(button('Create key'));
	await screen.findByDisplayValue('synthetic-pressure-key');
	expect(api.post).toHaveBeenCalledWith('/api/sync/clients', {
		account_id: 1,
		scopes: { pressure: 5 }
	});
	expect(handoff()[label]).toBe('consent version 5');
	await fireEvent.click(button('Done'));
	await screen.findByText(`Consent changed, pair again: ${label}`);
	details('Device no. 8').getByText(`${label}, consent version 5`);
	expect(screen.queryByText(/consent version 7/)).toBeNull();
});

it('keeps HealthKit scopes independent and shows each approved type’s own cursor', async () => {
	const steps = { source: 'device', purpose: 'healthkit_steps', revision: 3, granted: true };
	const sleep = { ...steps, purpose: 'healthkit_sleep', revision: 5 };
	const monitor = { ...steps, purpose: 'pressure' };
	const client = {
		...dates,
		id: 8,
		account_id: 1,
		scopes: { healthkit_steps: 3, healthkit_sleep: 5 },
		healthkit: { healthkit_steps: { cursor: 9, last_sync: '2026-01-02T03:00:00Z' } }
	};
	vi.mocked(api.get)
		.mockResolvedValueOnce([])
		.mockResolvedValueOnce([...consent, steps, sleep, monitor])
		.mockResolvedValueOnce([client])
		.mockResolvedValueOnce([...consent, { ...steps, revision: 7 }, sleep, monitor]);
	vi.mocked(api.post).mockResolvedValue({ ...client, token: 'synthetic-health-key' });
	render(DeviceSync, { account: 1, pairing: true });
	const health = within(await screen.findByRole('group', { name: 'Apple Health on an iPhone' }));
	const checkbox = health.getByLabelText<HTMLInputElement>('Steps');
	expect(checkbox.checked).toBe(false);
	const journal = screen.getByLabelText<HTMLInputElement>('Journal entries');
	await fireEvent.click(journal);
	expect(checkbox.disabled).toBe(true);
	await fireEvent.click(journal);
	await fireEvent.click(checkbox);
	expect(journal.disabled).toBe(true);
	expect(screen.getByLabelText<HTMLInputElement>('Blood pressure monitor').disabled).toBe(true);
	await fireEvent.click(health.getByLabelText('Sleep'));
	await fireEvent.click(button('Create key'));
	await screen.findByDisplayValue('synthetic-health-key');
	expect(api.post).toHaveBeenCalledWith('/api/sync/clients', {
		account_id: 1,
		scopes: client.scopes
	});
	await fireEvent.click(button('Done'));
	await screen.findByText('Consent changed, pair again: Steps');
	const phone = details('iPhone no. 8');
	phone.getByText(/^Steps, consent version 3, position 9\. Latest data 2 Jan 2026/);
	phone.getByText('Sleep, consent version 5, position 0. No data yet');
	expect(phone.queryByText(/^Paired .*position/)).toBeNull();
});

it('preserves the approved revisions in the handoff if refresh fails', async () => {
	vi.mocked(api.get)
		.mockResolvedValueOnce([])
		.mockResolvedValueOnce(consent)
		.mockRejectedValueOnce(new Error('offline'));
	await pair();
	await screen.findAllByText(/Cannot refresh device settings/);
	expect(handoff()).toMatchObject({
		'Journal entries': 'consent version 3',
		[work]: 'consent version 7'
	});
});

it('compares scope revisions only after consent loads, and offers nothing without it', async () => {
	const client = { ...dates, id: 42, account_id: 1, scopes: { calendar: 1, journal: 1 } };
	const pending = Promise.withResolvers<never>();
	const calendar = { source: 'device', purpose: 'calendar', granted: true, revision: 1 };
	let consents: () => unknown = () => pending.promise;
	vi.mocked(api.get).mockImplementation(async (path) =>
		path === '/api/consents' ? consents() : [client]
	);
	render(DeviceSync, { account: 1, pairing: true });
	await screen.findByRole('heading', { name: 'Device no. 42' });
	screen.getByText('Checking consent…');
	expect(screen.queryByText(/pair again/)).toBeNull();
	expect(screen.queryByText('No consent is turned on.')).toBeNull();
	expect(button('Create key').disabled).toBe(true);
	pending.reject(new Error('unavailable'));
	await screen.findByText('Consent status unavailable.');
	expect(screen.queryByText(/pair again/)).toBeNull();
	expect(screen.queryByText('No consent is turned on.')).toBeNull();
	expect(button('Create key').disabled).toBe(true);
	expect(button('Disconnect Device no. 42').disabled).toBe(false);

	consents = () => [calendar, { ...consent[0], revision: 3 }];
	await fireEvent.click(button('Refresh the list'));
	await screen.findByText('Consent changed, pair again: Journal entries');
	await fireEvent.click(screen.getByLabelText('Google Calendar'));
	expect(button('Create key').disabled).toBe(false);

	consents = () => [];
	await fireEvent.click(button('Refresh the list'));
	await screen.findByText('No consent is turned on.');
	expect(button('Create key').disabled).toBe(true);
});

it('refreshes the list and warns about unknown devices when pairing is unconfirmed', async () => {
	vi.mocked(api.get).mockImplementation(async (path) =>
		path === '/api/consents' ? consent : [{ ...grant, token: undefined }]
	);
	vi.mocked(api.post).mockRejectedValue(new Error('private detail'));
	render(DeviceSync, { account: 1, pairing: true });
	await fireEvent.click(await screen.findByLabelText('Journal entries'));
	await fireEvent.click(button('Create key'));
	await screen.findAllByText(/Pairing unconfirmed/);
	expect(api.get).toHaveBeenCalledTimes(4);
	expect(screen.queryByText('private detail')).toBeNull();
	expect(dialog().getByLabelText<HTMLInputElement>('Journal entries').checked).toBe(false);
});

it('disconnects one device only after a confirmation', async () => {
	const revoked = { ...grant, revoked_at: '2026-02-01T00:00:00Z' };
	vi.mocked(api.get)
		.mockResolvedValueOnce([grant])
		.mockResolvedValueOnce(consent)
		.mockResolvedValueOnce([revoked])
		.mockResolvedValueOnce(consent);
	render(DeviceSync, { account: 1 });
	await fireEvent.click(await screen.findByRole('button', { name: 'Disconnect Device no. 5' }));
	expect(api.post).not.toHaveBeenCalled();
	await waitFor(() => expect(button('Disconnect Device no. 5').disabled).toBe(false));
	await fireEvent.click(button('Disconnect device'));
	await screen.findByText('Disconnected on 1 Feb 2026');
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/sync/clients/revoke', {
		account_id: 1,
		id: 5
	});
	expect(screen.queryByRole('button', { name: 'Disconnect Device no. 5' })).toBeNull();
});
