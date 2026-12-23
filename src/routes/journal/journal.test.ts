import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { tick } from 'svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import { localTime, minutes, propose, type Entry } from './journal';
import Journal from './Journal.svelte';

vi.mock('$lib/apiClient', () => ({
	api: { get: vi.fn(), post: vi.fn() },
	ApiError: class extends Error {}
}));
afterEach(() => {
	cleanup();
	vi.useRealTimers();
	vi.resetAllMocks();
	vi.restoreAllMocks();
});

const consent = { source: 'doctorine', purpose: 'journal', revision: 1, granted: true };
async function skipCheckIn() {
	await fireEvent.click(await screen.findByText('Pomiń wpis'));
	await screen.findByText('Add entry');
	expect(api.post).not.toHaveBeenCalled();
}
async function setup(enabled = true, events: Entry[] = []) {
	vi.mocked(api.get).mockImplementation(async (path) =>
		path === '/api/consents' ? [{ ...consent, granted: enabled }] : events
	);
	render(Journal, { account: 7 });
	if (enabled) await skipCheckIn();
}
const button = (name: string) => screen.getByRole('button', { name });

it.each(['sleepiness', 'routine', 'manual'])(
	'reads a %s entry back on its intended day after midnight while browsing history',
	async (mode) => {
		vi.useFakeTimers({ toFake: ['Date'] });
		vi.setSystemTime(new Date('2026-12-22T23:50:00'));
		const routine = mode === 'routine';
		let granted = !routine;
		const entries: Entry[] = [];
		vi.mocked(api.get).mockImplementation(async (path, options) => {
			if (path === '/api/consents') return [{ ...consent, granted }];
			return entries.filter((e) => e.day === options?.query?.from && e.day === options?.query?.to);
		});
		vi.mocked(api.post).mockImplementation(async (path, body) => {
			if (path === '/api/consents') {
				granted = true;
				return consent;
			}
			const { entry } = body as { entry: Entry };
			const saved = { ...entry, day: entry.observed_at.slice(0, 10) };
			entries.push(saved);
			return saved;
		});
		async function visit(day: string) {
			const input = screen.getByLabelText('Journal day');
			await fireEvent.change(input, { target: { value: day } });
			await fireEvent.blur(input);
			await waitFor(() => expect(input.hasAttribute('disabled')).toBe(false));
		}
		render(Journal, { account: 7 });
		if (routine) await screen.findByText(/Grant Doctorine journal access/);
		else await skipCheckIn();
		await visit('2026-07-14');
		vi.setSystemTime(new Date('2026-12-23T00:10:35'));
		const expected = localTime(mode === 'manual' ? new Date('2026-07-14T00:10:35') : new Date());
		const action = routine
			? 'Grant Doctorine · Journal entries'
			: mode === 'manual'
				? 'Add entry'
				: 'Zapisz senność';
		await fireEvent.click(button(action));
		await fireEvent.change(
			await screen.findByLabelText(mode === 'sleepiness' ? 'Senność' : 'Energia'),
			{
				target: { value: '4' }
			}
		);
		vi.setSystemTime(new Date('2026-12-23T00:20:00'));
		await fireEvent.click(button(routine ? 'Zapisz wpis' : 'Confirm entry'));
		await screen.findByText('Entry saved.');
		expect(entries).toHaveLength(1);
		expect(entries[0].observed_at).toBe(expected);
		const day = expected.slice(0, 10);
		expect((screen.getByLabelText('Journal day') as HTMLInputElement).value).toBe(day);
		await visit('2026-12-22');
		await screen.findByText('No entries for this day.');
		await visit(day);
		await screen.findByText(expected.replace('T', ' '), { exact: false, selector: 'h3' });
		if (mode === 'manual') {
			await fireEvent.click(button('Correct'));
			await fireEvent.change(screen.getByLabelText('Energia'), { target: { value: '2' } });
			await fireEvent.click(button('Confirm entry'));
			expect(entries[1]).toMatchObject({
				revision: 2,
				observed_at: expected,
				scores: { energy: 2 }
			});
		}
	}
);

it('holds previous observations until a routine check-in is confirmed and distinguishes later events', async () => {
	const events: Entry[] = [
		{
			source: 'doctorine',
			kind: 'check_in',
			client_id: 'old',
			revision: 1,
			observed_at: '2026-02-01T10:00:00Z',
			scores: { pleasure: 3 }
		}
	];
	vi.mocked(api.get).mockImplementation(async (path) =>
		path === '/api/consents' ? [consent] : [...events]
	);
	vi.mocked(api.post).mockImplementation(async (_, body) => {
		const { entry } = body as { entry: Entry };
		events.push(entry);
		return entry;
	});
	render(Journal, { account: 7 });
	await screen.findByText('Krótki wpis na dziś');
	await fireEvent.change(screen.getByLabelText('Energia'), { target: { value: '4' } });
	await fireEvent.click(screen.getByText('Więcej pytań (opcjonalnie)'));
	await fireEvent.change(screen.getByLabelText('Czy udało się zacząć czynność?'), {
		target: { value: 'no_opportunity' }
	});
	expect(screen.queryByText('Tryb wpisu nieznany')).toBeNull();
	expect(api.get).toHaveBeenCalledExactlyOnceWith('/api/consents');
	expect(api.post).not.toHaveBeenCalled();
	await fireEvent.click(button('Zapisz wpis'));
	await screen.findByText('Wpis rutynowy');
	expect(screen.getByText('Nie było okazji')).toBeTruthy();
	expect(screen.getByText('Tryb wpisu nieznany')).toBeTruthy();
	expect(screen.queryByText(/Przyjemność po rozpoczęciu/)).toBeNull();
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
		account_id: 7,
		entry: {
			source: 'doctorine',
			client_id: expect.any(String),
			revision: 1,
			kind: 'check_in',
			provenance: 'routine',
			observed_at: expect.any(String),
			scores: { energy: 4 },
			activity_attempt: 'no_opportunity'
		}
	});
	async function recordSleepiness(intensity: number) {
		await fireEvent.click(button('Zapisz senność'));
		await fireEvent.change(screen.getByLabelText('Senność'), {
			target: { value: String(intensity) }
		});
		await fireEvent.click(button('Confirm entry'));
		await screen.findByText('Entry saved.');
		expect(events.at(-1)).toMatchObject({
			kind: 'sleepiness',
			provenance: 'spontaneous',
			revision: 1,
			intensity
		});
	}
	await recordSleepiness(3);
	await recordSleepiness(5);
	expect(events[2].client_id).not.toBe(events[3].client_id);
	expect(screen.getAllByText('Wpis spontaniczny')).toHaveLength(2);
});

it('keeps the voluntary entry ahead of history after a save fails', async () => {
	vi.mocked(api.get).mockResolvedValue([consent]);
	vi.mocked(api.post).mockRejectedValueOnce(new Error('unavailable'));
	render(Journal, { account: 7 });
	await fireEvent.change(await screen.findByLabelText('Senność'), { target: { value: '2' } });
	await fireEvent.click(button('Zapisz wpis'));
	await screen.findByText(/Save unavailable/);
	expect(api.get).toHaveBeenCalledExactlyOnceWith('/api/consents');
	expect(screen.queryByText('Show all revisions')).toBeNull();
	expect((screen.getByLabelText('Senność') as HTMLSelectElement).value).toBe('2');
});

it.each(['preview', 'correction'])('clears an optional duration from a %s', async (mode) => {
	const entry = {
		source: 'doctorine',
		client_id: 'nap',
		revision: 1,
		kind: 'nap',
		observed_at: '2026-07-14T14:30:00Z',
		ended_at: '2026-07-14T14:50:00Z'
	};
	await setup(true, mode === 'correction' ? [entry] : []);
	if (mode === 'correction') {
		await fireEvent.click(await screen.findByText('Correct'));
	} else {
		const input = await screen.findByLabelText('Describe one event in Polish');
		await fireEvent.input(input, { target: { value: 'Drzemka o 14:30 przez 20 minut' } });
		await fireEvent.click(button('Preview entry'));
	}
	const duration = screen.getByLabelText(/Duration in minutes/) as HTMLInputElement;
	expect(duration.value).toBe('20');
	await fireEvent.input(duration, { target: { value: '' } });
	vi.mocked(api.post).mockResolvedValueOnce({ day: '2026-07-14' });
	await fireEvent.click(button('Confirm entry'));
	await screen.findByText('Entry saved.');
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
		account_id: 7,
		entry: {
			source: 'doctorine',
			kind: 'nap',
			client_id: mode === 'correction' ? 'nap' : expect.any(String),
			...(mode === 'correction' ? {} : { provenance: 'spontaneous' }),
			revision: mode === 'correction' ? 2 : 1,
			observed_at: mode === 'correction' ? entry.observed_at : expect.any(String)
		}
	});
});

it('waits for Enter or blur before loading a keyboard-entered date', async () => {
	await setup();
	await screen.findByText('Add entry');
	const input = screen.getByLabelText('Journal day') as HTMLInputElement;
	input.focus();
	vi.mocked(api.get).mockClear();
	await fireEvent.change(input, { target: { value: '2025-01-02' } });
	expect(input.disabled).toBe(false);
	await fireEvent.change(input, { target: { value: '2025-10-24' } });
	expect(input.disabled).toBe(false);
	expect(api.get).not.toHaveBeenCalled();
	await fireEvent.keyDown(input, { key: 'Enter' });
	await waitFor(() =>
		expect(api.get).toHaveBeenLastCalledWith('/api/journal', {
			query: { from: '2025-10-24', to: '2025-10-24', history: 'false' }
		})
	);
	expect(api.get).toHaveBeenCalledTimes(2);
	await fireEvent.click(button('Add entry'));
	expect((screen.getByLabelText('Local start') as HTMLInputElement).value).toMatch(/^2025-10-24T/);
});

it.each([
	['2026-10-25T02:45:00.500123+02:00', '2026-10-25T02:15:00.500123+01:00', 'Europe/Warsaw'],
	['2026-01-02T00:00:00Z', '2026-01-02T00:01:30Z', 'UTC'],
	['2026-01-02T00:00:00Z', '2026-01-02T00:00:30Z', 'UTC'],
	['2026-01-02T00:00:00Z', '2026-01-02T00:00:00.000001Z', 'UTC']
])(
	'keeps an untouched time range ending at %s / %s during correction',
	async (observed_at, ended_at, timezone) => {
		const entry = {
			source: 'doctorine',
			client_id: 'precise',
			revision: 1,
			kind: 'hobby',
			activity: 'Test',
			observed_at,
			ended_at,
			timezone
		};
		await setup(true, [entry]);
		await screen.findByText('Correct');
		await fireEvent.click(button('Correct'));
		const duration = screen.getByLabelText(/Duration in minutes/) as HTMLInputElement;
		expect(duration.checkValidity()).toBe(true);
		await fireEvent.input(screen.getByLabelText(/Activity or detail/), {
			target: { value: 'Drawing' }
		});
		vi.mocked(api.post).mockResolvedValueOnce(entry);
		await fireEvent.click(button('Confirm entry'));
		expect(api.post).toHaveBeenCalledWith('/api/journal', {
			account_id: 7,
			entry: { ...entry, activity: 'Drawing', revision: 2 }
		});
	}
);

it('rejects repeated local clock times in previews', () => {
	const local = new Date('2026-10-25T02:30');
	const offset = local.getTimezoneOffset();
	vi.spyOn(Date.prototype, 'getTimezoneOffset').mockImplementation(function (this: Date) {
		return this.getTime() > local.getTime() ? offset + 60 : offset;
	});
	expect(propose('Drzemka o 02:30 przez 20 minut', '2026-10-25')).toBeNull();
});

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
	await setup();
	const input = await screen.findByLabelText('Describe one event in Polish');
	await fireEvent.input(input, { target: { value: 'Energia 3 o 10:20' } });
	await fireEvent.click(button('Preview entry'));
	expect((screen.getByLabelText('Energia') as HTMLSelectElement).value).toBe('3');
	expect(screen.queryByLabelText('Libido')).toBeNull();
	await fireEvent.click(button('Discard'));
	expect(api.post).not.toHaveBeenCalled();
	expect((screen.getByLabelText('Describe one event in Polish') as HTMLTextAreaElement).value).toBe(
		''
	);
});
it('requires explicit confirmation and retains the edited time and duration across retries', async () => {
	await setup();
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
			provenance: 'spontaneous',
			ended_at: '2026-07-15T00:20:00+01:30'
		}
	});
	vi.mocked(api.post).mockResolvedValueOnce({ day: '2026-07-14' });
	await fireEvent.click(button('Confirm entry'));
	await screen.findByText('Entry saved.');
	expect(api.post).toHaveBeenLastCalledWith('/api/journal', payload);
});
it('requires opt-in and binds the change to the displayed account', async () => {
	await setup(false);
	await screen.findByText(/Grant Doctorine journal access/);
	expect(screen.queryByRole('button', { name: 'Add entry' })).toBeNull();
	await fireEvent.click(button('Grant Doctorine · Journal entries'));
	expect(api.post).toHaveBeenCalledWith('/api/consents', {
		...consent,
		account_id: 7,
		revision: 2
	});
});
it.each([
	['context', 'Garmin · Sleep and activity clocks'],
	['extended', 'Garmin · Stress, recovery and training']
])('grants and revokes Garmin %s independently of journal entries', async (purpose, label) => {
	const scope = { source: 'garmin-personal', purpose };
	vi.mocked(api.get)
		.mockResolvedValueOnce([{ ...scope, granted: false, revision: 0 }])
		.mockResolvedValueOnce([])
		.mockResolvedValueOnce([{ ...scope, granted: true, revision: 1 }])
		.mockResolvedValueOnce([])
		.mockResolvedValueOnce([{ ...scope, granted: false, revision: 2 }])
		.mockResolvedValueOnce([]);
	render(Journal, { account: 7 });
	await fireEvent.click(await screen.findByRole('button', { name: 'Grant ' + label }));
	expect(api.post).toHaveBeenLastCalledWith('/api/consents', {
		...scope,
		account_id: 7,
		granted: true,
		revision: 1
	});
	await fireEvent.click(await screen.findByRole('button', { name: 'Revoke ' + label }));
	expect(api.post).toHaveBeenLastCalledWith('/api/consents', {
		...scope,
		account_id: 7,
		granted: false,
		revision: 2
	});
	await screen.findByRole('button', { name: 'Grant ' + label });
	expect(screen.queryByRole('button', { name: 'Add entry' })).toBeNull();
});

it('withdraws with a new revision even when collection is off', async () => {
	await setup(false, [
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

it('pairs, requests a safe menu and disconnects without sending journal text', async () => {
	let status = 'disconnected';
	vi.mocked(api.get).mockImplementation(async (path) => {
		if (path === '/api/consents') return [consent, { ...consent, source: 'telegram' }];
		if (path === '/api/journal/telegram') return { status };
		return [];
	});
	render(Journal, { account: 7 });
	await skipCheckIn();
	await screen.findByText('Send pairing button');
	await fireEvent.input(screen.getByLabelText('Describe one event in Polish'), {
		target: { value: 'discard-me' }
	});
	vi.mocked(api.post).mockResolvedValueOnce({ status: 'pending' });
	await fireEvent.click(button('Send pairing button'));
	await screen.findByText(/Tap Połącz/);
	expect(screen.queryByText('Send energy menu')).toBeNull();
	status = 'paired';
	await fireEvent.click(button('Refresh connection and entries'));
	await screen.findByText('Send energy menu');
	vi.mocked(api.post).mockResolvedValueOnce({ status: 'paired' });
	await fireEvent.click(button('Send energy menu'));
	await screen.findByText(/Cofnij ocenę/);
	vi.mocked(api.post).mockResolvedValueOnce({ status: 'disconnected' });
	await fireEvent.click(button('Disconnect Telegram'));
	await screen.findByText('Send pairing button');
	expect(vi.mocked(api.post).mock.calls).toEqual(
		['pair', 'menu', 'disconnect'].map((action) => [
			'/api/journal/telegram',
			{ account_id: 7, action }
		])
	);
});

it.each([
	['pair', 'disconnected', 'Send pairing button', 'pending'],
	['menu', 'paired', 'Send energy menu', 'paired']
])('disconnects while a Telegram %s request is stalled', async (request, status, label, late) => {
	vi.mocked(api.get).mockImplementation(async (path) => {
		if (path === '/api/consents') return [consent, { ...consent, source: 'telegram' }];
		if (path === '/api/journal/telegram') return { status };
		return [];
	});
	const send = Promise.withResolvers<{ status: string }>();
	vi.mocked(api.post)
		.mockReturnValueOnce(send.promise)
		.mockResolvedValueOnce({ status: 'disconnected' });
	render(Journal, { account: 7 });
	await skipCheckIn();
	(await screen.findByRole('button', { name: label })).click();
	await tick();
	button('Disconnect Telegram').click();
	await tick();
	expect(vi.mocked(api.post).mock.calls).toEqual(
		[request, 'disconnect'].map((action) => ['/api/journal/telegram', { account_id: 7, action }])
	);
	await screen.findByText(/Pair the dedicated bot/);
	send.resolve({ status: late });
	await send.promise;
	await tick();
	expect(screen.getByText(/Pair the dedicated bot/)).toBeTruthy();
	expect(button('Send pairing button').hasAttribute('disabled')).toBe(false);
	expect(screen.queryByText(/Menu sent|Tap Połącz|Disconnect Telegram/)).toBeNull();
});

it('limits Telegram entries to withdrawal in Doctorine', async () => {
	await setup(false, [
		{
			source: 'telegram',
			client_id: 'sample',
			revision: 1,
			kind: 'check_in',
			scores: { energy: 4 },
			observed_at: '2026-01-01T10:00:00Z'
		}
	]);
	await screen.findByText('Withdraw');
	expect(screen.queryByText('Correct')).toBeNull();
	expect(screen.queryByText('Send pairing button')).toBeNull();
	vi.spyOn(window, 'confirm').mockReturnValue(true);
	await fireEvent.click(button('Withdraw'));
	await screen.findByText('Entry withdrawn.');
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
		account_id: 7,
		entry: { source: 'telegram', client_id: 'sample', revision: 2, withdrawn: true }
	});
});

it('saves an explicit private interview schedule and can disable the persistent menu', async () => {
	const schedule = {
		morning: '',
		daytime: 0,
		evening: '',
		quiet_start: '',
		quiet_end: '',
		paused: false
	};
	const state = { status: 'paired', timezone: 'UTC', revision: 2, shortcut: true, schedule };
	vi.mocked(api.get).mockImplementation(async (path) => {
		if (path === '/api/consents') return [consent, { ...consent, source: 'telegram' }];
		if (path === '/api/journal/telegram') return state;
		return [];
	});
	render(Journal, { account: 7 });
	await skipCheckIn();
	await fireEvent.click(await screen.findByText(/Optional schedule/));
	expect(vi.mocked(api.post)).not.toHaveBeenCalled();
	await fireEvent.input(screen.getByLabelText('Morning before 11:00'), {
		target: { value: '08:15' }
	});
	await fireEvent.change(screen.getByLabelText(/Daytime interviews/), { target: { value: '2' } });
	await fireEvent.input(screen.getByLabelText('Evening from 18:00'), {
		target: { value: '19:45' }
	});
	const selected = {
		morning: '08:15',
		daytime: 2,
		evening: '19:45',
		quiet_start: '22:00',
		quiet_end: '07:00',
		paused: false
	};
	vi.mocked(api.post).mockResolvedValueOnce({ ...state, revision: 3, schedule: selected });
	await fireEvent.click(button('Save schedule'));
	await screen.findByText('Schedule saved.');
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal/telegram', {
		account_id: 7,
		action: 'schedule',
		revision: 2,
		schedule: selected
	});
	vi.mocked(api.post).mockResolvedValueOnce({
		...state,
		revision: 4,
		schedule: selected,
		shortcut: false
	});
	await fireEvent.click(button('Disable quick shortcut'));
	await screen.findByText('Quick shortcut disabled.');
	expect(api.post).toHaveBeenLastCalledWith('/api/journal/telegram', {
		account_id: 7,
		action: 'hide',
		revision: 3
	});
	expect(screen.queryByText('Disable quick shortcut')).toBeNull();
	await fireEvent.click(screen.getByLabelText('Pause interviews and quick shortcut'));
	vi.mocked(api.post).mockResolvedValueOnce({
		...state,
		revision: 5,
		schedule: { ...selected, paused: true }
	});
	await fireEvent.click(button('Save schedule'));
	await screen.findByText('Automatic prompts paused.');
	expect(api.post).toHaveBeenLastCalledWith('/api/journal/telegram', {
		account_id: 7,
		action: 'schedule',
		revision: 4,
		schedule: { ...selected, paused: true }
	});
});

it.each([true, false])(
	'loads a device summary only on request after a morning rating, available=%s',
	async (available) => {
		let day = '';
		vi.mocked(api.get).mockImplementation(async (path, options) => {
			if (path === '/api/consents') return [consent];
			if (path === '/api/journal') {
				day = String(options?.query?.from);
				return [
					{
						source: 'telegram',
						kind: 'check_in',
						observed_at: day + 'T08:00:00Z',
						revision: 1,
						scores: { morning_rest: 4 }
					}
				];
			}
			if (!available) throw new Error('unavailable');
			return [{ day, metric: 'sleep', definition: 'total', unit: 'min', value: 420 }];
		});
		render(Journal, { account: 7 });
		await screen.findByText('Krótki wpis na dziś');
		expect(api.get).toHaveBeenCalledExactlyOnceWith('/api/consents');
		expect(screen.queryByText('Show device summary')).toBeNull();
		expect(screen.queryByText('Show all revisions')).toBeNull();
		await skipCheckIn();
		const show = await screen.findByText('Show device summary');
		expect(vi.mocked(api.get).mock.calls.map(([path]) => path)).toEqual([
			'/api/consents',
			'/api/journal'
		]);
		await fireEvent.click(show);
		await screen.findByText(
			available ? 'Sleep duration · 420 min' : 'No device summary available for this day.'
		);
		expect(api.get).toHaveBeenLastCalledWith('/api/measurements/daily', {
			query: { from: day, to: day, metrics: 'sleep,sleep_score' }
		});
		expect(api.post).not.toHaveBeenCalled();
	}
);
