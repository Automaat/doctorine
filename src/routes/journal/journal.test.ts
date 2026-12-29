import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { toast } from '@smykla-skalski/sui';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import { amountText, journalGroups, localTime, minutes, propose, type Entry } from './journal';
import Journal from './Journal.svelte';
import { stubDialogs } from '$lib/testDialogs';
import { acts, choose, rate, rated } from './testing';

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
	vi.useRealTimers();
	vi.resetAllMocks();
	vi.restoreAllMocks();
});

const consent = { source: 'doctorine', purpose: 'journal', revision: 1, granted: true };
const off = 'The journal is off';
const add = (act: string) => choose('Add entry', act);
const announced = () =>
	waitFor(() => expect(toast).toHaveBeenLastCalledWith({ title: 'Entry saved' }));
async function skipCheckIn() {
	await fireEvent.click(await screen.findByRole('button', { name: 'Skip' }));
	await screen.findByRole('button', { name: 'Add entry' });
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
const phraseField = 'One event';
async function describe(text: string) {
	await fireEvent.input(await screen.findByLabelText(phraseField), { target: { value: text } });
	await fireEvent.click(button('Next'));
}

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
		if (routine) await screen.findByText(off);
		else await skipCheckIn();
		await visit('2026-07-14');
		vi.setSystemTime(new Date('2026-12-23T00:10:35'));
		const expected = localTime(mode === 'manual' ? new Date('2026-07-14T00:10:35') : new Date());
		if (routine) await fireEvent.click(button('Turn on the journal'));
		else await add(mode === 'manual' ? 'How I feel' : 'Sleepiness right now');
		const scale = mode === 'sleepiness' ? 'Sleepiness' : 'Energy';
		await screen.findByRole('radiogroup', { name: scale });
		await rate(scale, 4);
		vi.setSystemTime(new Date('2026-12-23T00:20:00'));
		await fireEvent.click(button(routine ? 'Save' : 'Save entry'));
		await announced();
		expect(entries).toHaveLength(1);
		expect(entries[0].observed_at).toBe(expected);
		const day = expected.slice(0, 10);
		await waitFor(() =>
			expect((screen.getByLabelText('Journal day') as HTMLInputElement).value).toBe(day)
		);
		await visit('2026-12-22');
		await screen.findByText('No entries for this day');
		await visit(day);
		await screen.findByText(expected.slice(11, 16));
		if (mode === 'manual') {
			await choose(/^Entry options/, 'Correct');
			await rate('Energy', 2);
			await fireEvent.click(button('Save entry'));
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
	await screen.findByText('How do you feel right now?');
	await rate('Energy', 4);
	await fireEvent.change(screen.getByLabelText('Did you manage to start an activity?'), {
		target: { value: 'no_opportunity' }
	});
	expect(screen.queryByRole('heading', { name: 'How I feel' })).toBeNull();
	expect(api.get).toHaveBeenCalledExactlyOnceWith('/api/consents');
	expect(api.post).not.toHaveBeenCalled();
	await fireEvent.click(button('Save'));
	const routine = (await screen.findByText('Daily check-in')).closest('li') as HTMLElement;
	expect(within(routine).getByText('Had no chance')).toBeTruthy();
	expect(screen.getByRole('heading', { name: 'How I feel' })).toBeTruthy();
	expect(screen.queryByText(/Enjoyment after starting/)).toBeNull();
	await choose(/^Entry options: How I feel/, 'Details');
	expect(screen.getByText('Type').nextElementSibling?.textContent?.trim()).toBe('unknown');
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
	async function recordSleepiness(intensity: number, total: number) {
		await add('Sleepiness right now');
		await rate('Sleepiness', intensity);
		await fireEvent.click(button('Save entry'));
		await waitFor(() =>
			expect(screen.getAllByRole('heading', { name: 'Sleepiness right now' })).toHaveLength(total)
		);
		expect(events.at(-1)).toMatchObject({
			kind: 'sleepiness',
			provenance: 'spontaneous',
			revision: 1,
			intensity
		});
	}
	await recordSleepiness(3, 1);
	await recordSleepiness(5, 2);
	expect(events[2].client_id).not.toBe(events[3].client_id);
});

it('keeps the voluntary entry ahead of history after a save fails', async () => {
	vi.mocked(api.get).mockResolvedValue([consent]);
	vi.mocked(api.post).mockRejectedValueOnce(new Error('unavailable'));
	render(Journal, { account: 7 });
	await screen.findByRole('radiogroup', { name: 'Sleepiness' });
	await rate('Sleepiness', 2);
	await fireEvent.click(button('Save'));
	await screen.findByText(/The save is not confirmed/);
	expect(api.get).toHaveBeenCalledExactlyOnceWith('/api/consents');
	expect(screen.queryByText('Change history')).toBeNull();
	expect(screen.queryByText('unavailable')).toBeNull();
	expect(rated('Sleepiness')).toBe(2);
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
		await choose(/^Entry options: Nap/, 'Correct');
	} else {
		await describe('Drzemka o 14:30 przez 20 minut');
	}
	const duration = screen.getByLabelText(/Duration in minutes/) as HTMLInputElement;
	expect(duration.value).toBe('20');
	await fireEvent.input(duration, { target: { value: '' } });
	vi.mocked(api.post).mockResolvedValueOnce({ day: '2026-07-14' });
	await fireEvent.click(button('Save entry'));
	await announced();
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
	await add('How I feel');
	expect((screen.getByLabelText('Date and time') as HTMLInputElement).value).toMatch(
		/^2025-10-24T/
	);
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
		await choose(/^Entry options/, 'Correct');
		const duration = screen.getByLabelText(/Duration in minutes/) as HTMLInputElement;
		expect(duration.checkValidity()).toBe(true);
		await fireEvent.input(screen.getByLabelText(/What exactly/), {
			target: { value: 'Drawing' }
		});
		vi.mocked(api.post).mockResolvedValueOnce(entry);
		await fireEvent.click(button('Save entry'));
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
it('reads caffeine times and units without assuming a dose', () => {
	const day = '2026-10-25';
	expect(propose('Coffee at 02:30 +02:00', day)).toEqual({
		kind: 'caffeine',
		observed_at: day + 'T02:30:00+02:00'
	});
	expect(propose('Kofeina o 02:30+01:00 0 mg', day)).toEqual({
		kind: 'caffeine',
		observed_at: day + 'T02:30:00+01:00',
		amount: 0,
		unit: 'mg'
	});
	expect(propose('Kawa o 10:15 42,5 mg', day)).toMatchObject({ amount: 42.5, unit: 'mg' });
	expect(propose('Caffeine at 9:15 240 ml', day)).toMatchObject({ amount: 240, unit: 'ml' });
	for (const suffix of [
		'0 ml',
		'-2 mg',
		'100001 mg',
		'1 cup',
		'60',
		'60 mg and coffee',
		'+14:01',
		'-00:00'
	]) {
		expect(propose('Coffee at 08:00 ' + suffix, day)).toBeNull();
	}
});

it('rejects ambiguous time ranges and thousands separators in a caffeine preview', () => {
	const day = '2026-07-14';
	for (const phrase of [
		'Kawa 10:00-11:00',
		'Coffee at 10:00 1,000 ml',
		'Coffee at 10:00 1,000 mg',
		'Kawa o 10:00 1.000 mg'
	]) {
		expect(propose(phrase, day)).toBeNull();
	}
	expect(propose('Coffee at 10:00 -04:00 1000 ml', day)).toEqual({
		kind: 'caffeine',
		observed_at: day + 'T10:00:00-04:00',
		amount: 1000,
		unit: 'ml'
	});
});

it('labels caffeine dose separately from volume and unknown dose', () => {
	const entry: Entry = {
		source: 'doctorine',
		client_id: 'cup',
		revision: 1,
		kind: 'caffeine',
		observed_at: '2026-06-02T09:00:00Z'
	};
	expect(amountText(entry)).toBe('Caffeine dose unknown');
	expect(amountText({ ...entry, amount: 0, unit: 'mg' })).toBe('0 mg');
	expect(amountText({ ...entry, amount: 0.001, unit: 'mg' })).toBe('0.001 mg');
	expect(amountText({ ...entry, amount: 250, unit: 'ml' })).toBe('250 ml · Caffeine dose unknown');
	document.documentElement.lang = 'pl';
	expect(amountText({ ...entry, amount: 42.5, unit: 'mg' })).toBe('42,5 mg');
	expect(amountText(entry)).toBe('Dawka kofeiny nieznana');
});

it('previews an English caffeine entry and saves an explicit zero only on confirmation', async () => {
	await setup();
	await describe('Coffee at 10:00 +05:45 0 mg');
	expect((screen.getByLabelText('Caffeine dose (optional)') as HTMLInputElement).value).toBe('0');
	expect(api.post).not.toHaveBeenCalled();
	vi.mocked(api.post).mockResolvedValueOnce({ day: '2026-07-14' });
	await fireEvent.click(button('Save entry'));
	await announced();
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
		account_id: 7,
		entry: {
			source: 'doctorine',
			client_id: expect.any(String),
			revision: 1,
			kind: 'caffeine',
			provenance: 'spontaneous',
			observed_at: expect.stringMatching(/T10:00:00\+05:45$/),
			amount: 0,
			unit: 'mg'
		}
	});
});

it('previews locally and discards without writing', async () => {
	await setup();
	await describe('Energia 3 o 10:20');
	expect(rated('Energy')).toBe(3);
	expect(screen.queryByRole('radiogroup', { name: 'Libido' })).toBeNull();
	await fireEvent.click(button('Cancel'));
	await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
	expect(api.post).not.toHaveBeenCalled();
	expect((screen.getByLabelText(phraseField) as HTMLInputElement).value).toBe('');
});
it('explains an unreadable phrase and keeps it for editing', async () => {
	await setup();
	await describe('Drzemka po obiedzie');
	await screen.findByText(/Write one event with its exact time/);
	expect(screen.queryByRole('dialog')).toBeNull();
	expect((screen.getByLabelText(phraseField) as HTMLInputElement).value).toBe(
		'Drzemka po obiedzie'
	);
	expect(api.post).not.toHaveBeenCalled();
});
it('requires explicit confirmation and retains the edited time and duration across retries', async () => {
	await setup();
	await describe('Drzemka o 14:30 przez 20 minut');
	await fireEvent.input(screen.getByLabelText(/Duration in minutes/), { target: { value: '25' } });
	await fireEvent.input(screen.getByLabelText('Date and time'), {
		target: { value: '2026-07-14T23:55' }
	});
	await fireEvent.input(screen.getByLabelText('UTC offset'), { target: { value: '+01:30' } });
	expect(api.post).not.toHaveBeenCalled();
	vi.mocked(api.post).mockRejectedValueOnce(new Error('private content'));
	await fireEvent.click(button('Save entry'));
	await screen.findByText(/The save is not confirmed/);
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
	await fireEvent.click(button('Save entry'));
	await announced();
	expect(api.post).toHaveBeenLastCalledWith('/api/journal', payload);
});
it('follows the clock of the chosen date unless the offset was typed', async () => {
	vi.spyOn(Date.prototype, 'getTimezoneOffset').mockImplementation(function (this: Date) {
		return this.getUTCMonth() === 6 ? -120 : -60;
	});
	await setup();
	await add('Sleepiness right now');
	const clock = await screen.findByLabelText('Date and time');
	const offset = screen.getByLabelText('UTC offset') as HTMLInputElement;
	const move = async (value: string) => {
		await fireEvent.input(clock, { target: { value } });
		await fireEvent.change(clock);
	};
	await move('2026-07-14T10:00');
	expect(offset.value).toBe('+02:00');
	await move('2026-01-14T10:00');
	expect(offset.value).toBe('+01:00');
	await fireEvent.input(offset, { target: { value: '+05:45' } });
	await move('2026-07-14T10:00');
	expect(offset.value).toBe('+05:45');
});
it('speaks Polish by default, from the invitation to a saved day', async () => {
	document.documentElement.lang = 'pl';
	await setup(false, [
		{
			source: 'device',
			client_id: 'dose',
			revision: 1,
			kind: 'supplement',
			observed_at: '2026-07-14T09:00:00Z',
			amount: 2,
			unit: 'dose'
		}
	]);
	await screen.findByText('Dziennik jest wyłączony');
	expect(button('Włącz dziennik')).toBeTruthy();
	const row = (await screen.findByText('Suplement przyjęty')).closest('li');
	expect(row?.textContent).toMatch(/09:00.*2 porcje.*urządzenie/s);
	const [correct] = (await acts(/^Opcje wpisu/)).items;
	expect(correct.name).toMatch(/^Popraw\s*Najpierw włącz dziennik/);
});
it('invites once, turns on only the journal and binds the change to the displayed account', async () => {
	vi.mocked(api.get).mockImplementation(async (path) =>
		path === '/api/consents'
			? [
					{ source: 'open_meteo', purpose: 'weather', granted: false, revision: 0 },
					{ ...consent, source: 'telegram', granted: false, revision: 0 },
					{ ...consent, granted: false, revision: 0 }
				]
			: []
	);
	render(Journal, { account: 7 });
	await screen.findByText(off);
	expect(screen.queryByRole('button', { name: 'Add entry' })).toBeNull();
	expect(screen.queryByLabelText('Journal day')).toBeNull();
	expect(
		screen.getByRole('link', { name: 'Other sources and consents' }).getAttribute('href')
	).toBe('/settings/privacy');
	await fireEvent.click(button('Turn on the journal'));
	await waitFor(() => expect(api.get).toHaveBeenCalledTimes(4));
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/consents', {
		...consent,
		account_id: 7,
		revision: 1
	});
});
it('says when turning the journal on is not confirmed and reads the state again', async () => {
	await setup(false);
	await screen.findByText(off);
	vi.mocked(api.get).mockClear();
	vi.mocked(api.post).mockRejectedValueOnce(new Error('private content'));
	await fireEvent.click(button('Turn on the journal'));
	await screen.findByText(/The change is not confirmed/);
	expect(screen.queryByText('private content')).toBeNull();
	expect(vi.mocked(api.get).mock.calls.map(([path]) => path)).toEqual([
		'/api/consents',
		'/api/journal'
	]);
});
it('never calls a failed load an empty or switched off journal', async () => {
	vi.mocked(api.get).mockRejectedValueOnce(new Error('internal detail'));
	render(Journal, { account: 7 });
	await screen.findByText('The journal could not load');
	expect(screen.queryByText(off)).toBeNull();
	expect(screen.queryByText('internal detail')).toBeNull();
	vi.mocked(api.get).mockImplementation(async (path) => {
		if (path === '/api/consents') return [{ ...consent, granted: false }];
		throw new Error('internal detail');
	});
	await fireEvent.click(button('Try again'));
	await screen.findByText('Entries could not load');
	expect(screen.queryByText('No entries for this day')).toBeNull();
});
it('steps between days and never shows a late day', async () => {
	await setup();
	const input = screen.getByLabelText('Journal day') as HTMLInputElement;
	const start = input.value;
	const late = Promise.withResolvers<Entry[]>();
	vi.mocked(api.get)
		.mockResolvedValueOnce([{ ...consent }])
		.mockReturnValueOnce(late.promise);
	await fireEvent.click(button('Previous day'));
	await waitFor(() => expect(input.value).not.toBe(start));
	await fireEvent.click(button('Today'));
	await screen.findByText('No entries for this day');
	expect(input.value).toBe(start);
	late.resolve([
		{
			source: 'doctorine',
			client_id: 'late',
			revision: 1,
			kind: 'nap',
			observed_at: '2026-07-14T14:30:00Z'
		}
	]);
	await late.promise;
	await new Promise((resolve) => setTimeout(resolve, 0));
	expect(screen.queryByRole('heading', { name: 'Nap' })).toBeNull();
	expect(screen.queryByRole('button', { name: 'Today' })).toBeNull();
});
it('keeps versions out of the day and groups them on request', async () => {
	const nap = {
		source: 'doctorine',
		client_id: 'nap',
		kind: 'nap',
		observed_at: '2026-07-14T14:30:00Z'
	};
	await setup(true, [
		{ ...nap, revision: 2, withdrawn: true, observed_at: undefined, kind: undefined } as never,
		{ ...nap, revision: 1 }
	]);
	expect(screen.queryByText(/version/i)).toBeNull();
	await fireEvent.click(button('Change history'));
	await waitFor(() =>
		expect(api.get).toHaveBeenLastCalledWith('/api/journal', {
			query: expect.objectContaining({ history: 'true' })
		})
	);
	expect((await screen.findByText('version 1')).closest('li')?.textContent).toContain('Nap');
	expect(screen.getByText('version 2').closest('li')?.textContent).toContain('Entry withdrawn');
	expect(screen.queryByRole('button', { name: /^Entry options/ })).toBeNull();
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
	await choose(/^Entry options/, 'Withdraw');
	expect(api.post).not.toHaveBeenCalled();
	await fireEvent.click(button('Withdraw entry'));
	await waitFor(() =>
		expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
			account_id: 7,
			entry: { source: 'doctorine', client_id: 'offline', revision: 3, withdrawn: true }
		})
	);
});

it('asks again after an unconfirmed withdrawal instead of calling it unchanged', async () => {
	await setup(true, [
		{
			source: 'doctorine',
			client_id: 'nap',
			revision: 1,
			kind: 'nap',
			observed_at: '2026-07-14T14:30:00Z'
		}
	]);
	await choose(/^Entry options/, 'Withdraw');
	vi.mocked(api.post).mockRejectedValueOnce(new Error('private content'));
	await fireEvent.click(button('Withdraw entry'));
	await screen.findByText(/The withdrawal is not confirmed/);
	expect(screen.queryByText('private content')).toBeNull();
	expect(toast).not.toHaveBeenCalled();
});

it('records a body signal without inferring any sleepiness', async () => {
	const saved: Entry[] = [];
	vi.mocked(api.post).mockImplementation(async (_, body) => {
		const { entry } = body as { entry: Entry };
		saved.push(entry);
		return entry;
	});
	await setup(true, saved);
	await add('Body signals');
	expect(rated('Sleepiness')).toBeUndefined();
	await fireEvent.click(button('Save entry'));
	await screen.findByRole('heading', { name: 'Yawning' });
	expect(saved).toEqual([
		{
			client_id: expect.any(String),
			revision: 1,
			source: 'doctorine',
			kind: 'yawning',
			observed_at: expect.any(String),
			provenance: 'spontaneous'
		}
	]);
});

const answer: Entry = {
	source: 'telegram',
	kind: 'check_in',
	client_id: 'a',
	revision: 1,
	observed_at: '2026-03-20T08:12:02+01:00',
	scores: { energy: 2 }
};

it('keeps new daytime scores distinct from past focus and one-tap events', async () => {
	await setup(true, [
		{ ...answer, client_id: 'e', kind: 'signal_yawning', scores: undefined },
		{ ...answer, client_id: 'd', scores: { sensory_overload: 4 } },
		{ ...answer, client_id: 'c', scores: { switch_difficulty: 3 } },
		{ ...answer, client_id: 'b', scores: { directed_focus: 5 } },
		{ ...answer, scores: { focus: 2 } }
	]);
	expect(await screen.findByRole('heading', { name: 'I’m yawning a lot' })).toBeTruthy();
	for (const label of [
		'Focus',
		'Ease of focusing on the intended task',
		'Difficulty switching tasks',
		'Sensory overload'
	])
		expect(screen.getByText(label)).toBeTruthy();
});

it('shares an hourly heading without merging answers, actions or history', async () => {
	await setup(true, [
		{ ...answer, client_id: 'c', observed_at: '2026-03-20T08:59:27+01:00', scores: { energy: 5 } },
		{ ...answer, client_id: 'b', scores: { mood: 3 } },
		answer
	]);
	const group = (await screen.findByText('Telegram')).closest('li') as HTMLElement;
	expect(within(group).getByRole('heading', { name: 'How I feel' })).toBeTruthy();
	expect(within(group).getByText('08:12')).toBeTruthy();
	expect(within(group).getByText('08:59')).toBeTruthy();
	expect(
		within(group)
			.getAllByText('Energy')
			.map((e) => e.closest('li')?.textContent?.replace(/\s/g, ''))
	).toEqual(['Energy2/5', 'Energy5/5']);
	expect(within(group).getAllByRole('button', { name: /^Entry options/ })).toHaveLength(3);
	await choose(/^Entry options: How I feel, Mood/, 'Withdraw');
	expect(screen.getByRole('alertdialog').textContent).toContain('Mood 3/5');
	await fireEvent.click(button('Withdraw entry'));
	await waitFor(() =>
		expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
			account_id: 7,
			entry: { source: 'telegram', client_id: 'b', revision: 2, withdrawn: true }
		})
	);
	await fireEvent.click(button('Change history'));
	await waitFor(() => expect(screen.getAllByText('Telegram')).toHaveLength(3));
});

it('separates dates, clock hours, repeated hours, sources and daily check-ins', () => {
	const manual = { ...answer, source: 'doctorine' };
	const entries: Entry[] = [
		answer,
		{ ...answer, client_id: 'hour', observed_at: '2026-03-20T09:00:00+01:00' },
		{ ...answer, client_id: 'dst', observed_at: '2026-03-20T08:12:00+02:00' },
		{ ...answer, client_id: 'day', observed_at: '2026-03-21T08:12:00+01:00' },
		manual,
		{ ...manual, client_id: 'voluntary', provenance: 'spontaneous' },
		{ ...manual, client_id: 'routine', provenance: 'routine' },
		{ ...manual, client_id: 'routine2', provenance: 'routine' },
		{ ...manual, client_id: 'attempt', activity_attempt: 'attempted' },
		{ ...manual, client_id: 'answer-no', yawned: false },
		{ ...manual, client_id: 'answer-yes', uneasy: true },
		{ ...manual, client_id: 'boredom', bored: false }
	];
	expect(journalGroups(entries).size).toBe(entries.length);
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
	expect((await screen.findByText('Telegram')).closest('li')?.textContent).toContain('Energy');
	expect((await acts(/^Entry options/)).items.map(({ name }) => name)).toEqual([
		'Details',
		'Withdraw'
	]);
	await choose(/^Entry options/, 'Withdraw');
	await fireEvent.click(button('Withdraw entry'));
	await waitFor(() => expect(toast).toHaveBeenCalledWith({ title: 'Entry withdrawn' }));
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
		account_id: 7,
		entry: { source: 'telegram', client_id: 'sample', revision: 2, withdrawn: true }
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
		await screen.findByText('How do you feel right now?');
		expect(api.get).toHaveBeenCalledExactlyOnceWith('/api/consents');
		expect(screen.queryByText('Show sleep from your watch')).toBeNull();
		expect(screen.queryByText('Change history')).toBeNull();
		await skipCheckIn();
		const show = await screen.findByText('Show sleep from your watch');
		expect(vi.mocked(api.get).mock.calls.map(([path]) => path)).toEqual([
			'/api/consents',
			'/api/journal'
		]);
		await fireEvent.click(show);
		await screen.findByText(available ? 'Sleep 7 h' : 'Your watch has no sleep for this night');
		expect(api.get).toHaveBeenLastCalledWith('/api/measurements/daily', {
			query: { from: day, to: day, metrics: 'sleep,sleep_score' }
		});
		expect(api.post).not.toHaveBeenCalled();
	}
);
