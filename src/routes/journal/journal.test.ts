import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import { minutes, propose, type Entry } from './journal';
import Journal from './Journal.svelte';

vi.mock('$lib/apiClient', () => ({
	api: { get: vi.fn(), post: vi.fn() },
	ApiError: class extends Error {}
}));
afterEach(() => {
	cleanup();
	vi.resetAllMocks();
	vi.restoreAllMocks();
});

const consent = { source: 'doctorine', purpose: 'journal', revision: 1, granted: true };
function setup(enabled = true, events: Entry[] = []) {
	vi.mocked(api.get).mockImplementation(async (path) =>
		path === '/api/consents' ? [{ ...consent, granted: enabled }] : events
	);
	render(Journal, { account: 7 });
}
const button = (name: string) => screen.getByRole('button', { name });

it('fails closed on ambiguous, invalid or unsupported text', () => {
	for (const phrase of [
		'Drzemka po obiedzie',
		'kawa o 12:00 albo 13:00',
		'energia 6 o 12:00',
		'Drzemka o 24:80',
		'hobby 10:00 10 mg',
		'drzemka 14:15 przez 0 minut',
		'Posiłek 12:00 i kawa 13:20'
	]) {
		expect(propose(phrase, '2026-07-14')).toBeNull();
	}
	expect(propose('Nastrój 2/5 o 8:05', '2026-07-14')).toMatchObject({
		kind: 'check_in',
		scores: { mood: 2 }
	});
	expect(propose('Kawa o 08:15 60 mg', '2026-07-14')).toMatchObject({
		kind: 'caffeine',
		amount: 60,
		unit: 'mg'
	});
	expect(minutes(propose('Drzemka 23:45 30 min', '2026-07-14') as Entry)).toBe(30);
});
it('previews locally and discards without writing', async () => {
	setup();
	const input = await screen.findByLabelText('Describe one event in Polish');
	await fireEvent.input(input, { target: { value: 'Energia 3 o 10:20' } });
	await fireEvent.click(button('Preview entry'));
	expect((screen.getByLabelText('Energy') as HTMLSelectElement).value).toBe('3');
	expect(screen.queryByLabelText('Libido')).toBeNull();
	await fireEvent.click(button('Discard'));
	expect(api.post).not.toHaveBeenCalled();
	expect((screen.getByLabelText('Describe one event in Polish') as HTMLTextAreaElement).value).toBe(
		''
	);
});
it('requires explicit confirmation and retains the edited time and duration across retries', async () => {
	setup();
	const input = await screen.findByLabelText('Describe one event in Polish');
	await fireEvent.input(input, { target: { value: 'Drzemka o 14:30 przez 20 minut' } });
	await fireEvent.click(button('Preview entry'));
	await fireEvent.input(screen.getByLabelText(/Duration in minutes/), { target: { value: '25' } });
	await fireEvent.input(screen.getByLabelText('Local start'), {
		target: { value: '2026-07-14T23:55' }
	});
	await fireEvent.input(screen.getByLabelText('UTC offset'), { target: { value: '+01:30' } });
	expect(api.post).not.toHaveBeenCalled();
	vi.mocked(api.post).mockRejectedValueOnce(new Error('private content'));
	await fireEvent.click(button('Confirm entry'));
	await screen.findByText(/Save unavailable/);
	expect(screen.queryByText('private content')).toBeNull();
	const payload = vi.mocked(api.post).mock.calls[0][1];
	expect(payload).toEqual({
		account_id: 7,
		entry: {
			source: 'doctorine',
			kind: 'nap',
			client_id: expect.any(String),
			revision: 1,
			observed_at: '2026-07-14T23:55:00+01:30',
			ended_at: '2026-07-15T00:20:00+01:30'
		}
	});
	vi.mocked(api.post).mockResolvedValueOnce({ day: '2026-07-14' });
	await fireEvent.click(button('Confirm entry'));
	await screen.findByText('Entry saved.');
	expect(api.post).toHaveBeenLastCalledWith('/api/journal', payload);
});
it('requires opt-in and binds the change to the displayed account', async () => {
	setup(false);
	await screen.findByText(/Grant Doctorine journal access/);
	expect(screen.queryByRole('button', { name: 'Add entry' })).toBeNull();
	await fireEvent.click(button('Grant Doctorine · Journal entries'));
	expect(api.post).toHaveBeenCalledWith('/api/consents', {
		...consent,
		account_id: 7,
		revision: 2
	});
});
it('withdraws with a new revision even when collection is off', async () => {
	setup(false, [
		{
			source: 'doctorine',
			client_id: 'offline',
			revision: 2,
			kind: 'focus',
			observed_at: '2026-07-14T11:10:00Z'
		}
	]);
	vi.spyOn(window, 'confirm').mockReturnValue(true);
	await screen.findByText('Withdraw');
	await fireEvent.click(button('Withdraw'));
	await waitFor(() =>
		expect(api.post).toHaveBeenCalledWith('/api/journal', {
			account_id: 7,
			entry: { source: 'doctorine', client_id: 'offline', revision: 3, withdrawn: true }
		})
	);
});
