import { toast } from '@smykla-skalski/sui';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { tick } from 'svelte';
import { afterEach, beforeAll, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import { stubDialogs } from '$lib/testDialogs';
import { consentGroups, type Consent } from './consents';
import Consents from './Consents.svelte';

vi.mock('$lib/apiClient', () => ({
	api: { get: vi.fn(), post: vi.fn() },
	ApiError: class extends Error {}
}));
vi.mock('@smykla-skalski/sui', async (original) => ({
	...(await original<typeof import('@smykla-skalski/sui')>()),
	toast: vi.fn()
}));
beforeAll(stubDialogs);
afterEach(() => {
	cleanup();
	vi.resetAllMocks();
});

const catalog = [
	'doctorine/journal',
	'doctorine/sensitive',
	'telegram/journal',
	'telegram/reporting',
	'garmin-personal/context',
	'garmin-personal/extended',
	'home-assistant/presence',
	'home-assistant/temperature',
	'home-assistant/humidity',
	'home-assistant/light',
	'open_meteo/weather',
	'open_meteo/air',
	'device/calendar',
	'device/work',
	'device/reading',
	'device/photography',
	'device/music',
	'device/nutrition',
	'device/movies',
	'device/pressure',
	'device/healthkit_steps',
	'device/healthkit_sleep',
	'device/healthkit_resting_heart_rate',
	'device/healthkit_weight',
	'device/healthkit_blood_pressure'
].map((key): Consent => {
	const [source, purpose] = key.split('/');
	return { source, purpose, granted: false, revision: 0 };
});
const consent: Consent = { source: 'doctorine', purpose: 'journal', revision: 1, granted: true };
const path = '/api/consents';
const button = (name: string) => screen.getByRole('button', { name });
const toggle = (name: string) => screen.findByRole<HTMLInputElement>('switch', { name });
const unconfirmed = /Consent change unconfirmed/;

/** Answers like the server: a change must carry the next revision. */
function serve(consents: Consent[]) {
	const saved = consents.map((item) => ({ ...item }));
	vi.mocked(api.get).mockImplementation(async (route) =>
		route === path ? saved.map((item) => ({ ...item })) : { status: 'unavailable' }
	);
	vi.mocked(api.post).mockImplementation(async (_, body) => {
		const next = body as Consent;
		const old = saved.find(
			({ source, purpose }) => source === next.source && purpose === next.purpose
		);
		if (!old || next.revision !== old.revision + 1) throw new Error('conflict');
		return Object.assign(old, {
			granted: next.granted,
			revision: next.revision,
			history: next.history
		});
	});
	return saved;
}

it('names every consent the server offers and says in one line what it saves', () => {
	for (const lang of ['pl', 'en']) {
		document.documentElement.lang = lang;
		const groups = consentGroups(catalog);
		expect(groups.map(({ rows }) => rows.length)).toEqual([4, 2, 4, 2, 8, 5]);
		const rows = groups.flatMap((group) => group.rows);
		const movies = rows.find((row) => row.consent.purpose === 'movies');
		expect(movies?.why).toMatch(
			lang === 'pl' ? /liczbę zaobserwowanych odtworzeń/ : /number of observed playbacks/
		);
		for (const { name, why } of rows) {
			expect(name).not.toMatch(/[_/]/);
			expect(why).toMatch(lang === 'pl' ? /^(Zapisuje|Dodaje)/ : /^(Saves|Adds)/);
		}
	}
	const unknown = { source: 'device', purpose: 'new_kind', granted: true, revision: 1 };
	expect(consentGroups([unknown])).toEqual([
		{ key: 'other', title: 'Other', rows: [{ name: 'device · new_kind', consent: unknown }] }
	]);
});

it('shows the list under its anchor, in Polish by default', async () => {
	document.documentElement.lang = 'pl';
	serve(catalog);
	const { container } = render(Consents, { account: 7 });
	expect(container.querySelector('#consent')).toBeTruthy();
	await toggle('Wpisy w dzienniku');
	expect(screen.getByRole('combobox', { name: 'Oceny z Telegrama w raportach' })).toBeTruthy();
	expect(screen.getAllByRole('switch')).toHaveLength(24);
	expect(screen.getAllByRole('heading', { level: 2 }).map((title) => title.textContent)).toEqual([
		'Dziennik',
		'Zegarek Garmin',
		'Dom',
		'Pogoda i powietrze',
		'Komputer i aplikacje',
		'Telefon'
	]);
	expect(api.post).not.toHaveBeenCalled();
});

it('requires opt-in and binds the change to the displayed account', async () => {
	serve([{ ...consent, granted: false }]);
	render(Consents, { account: 7 });
	const journal = await toggle('Journal entries');
	expect(journal.checked).toBe(false);
	await fireEvent.click(journal);
	expect(api.post).toHaveBeenCalledExactlyOnceWith(path, {
		...consent,
		account_id: 7,
		revision: 2
	});
	await waitFor(() => expect(journal.getAttribute('aria-busy')).toBeNull());
	expect(journal.checked).toBe(true);
	expect(api.get).toHaveBeenCalledTimes(2);
});

it.each([
	['context', 'Sleep times and workout type'],
	['extended', 'Stress, recovery and training']
])('grants and revokes Garmin %s independently of journal entries', async (purpose, label) => {
	const scope = { source: 'garmin-personal', purpose };
	serve([
		{ ...scope, granted: false, revision: 0 },
		{ ...consent, granted: false }
	]);
	render(Consents, { account: 7 });
	const control = await toggle(label);
	await fireEvent.click(control);
	expect(api.post).toHaveBeenLastCalledWith(path, {
		...scope,
		account_id: 7,
		granted: true,
		revision: 1
	});
	await waitFor(() => expect(control.getAttribute('aria-busy')).toBeNull());
	await fireEvent.click(control);
	await waitFor(() =>
		expect(api.post).toHaveBeenLastCalledWith(path, {
			...scope,
			account_id: 7,
			granted: false,
			revision: 2
		})
	);
	await waitFor(() => expect(control.getAttribute('aria-busy')).toBeNull());
	expect(control.checked).toBe(false);
	expect((await toggle('Journal entries')).checked).toBe(false);
	expect(api.post).toHaveBeenCalledTimes(2);
});

it('returns to the server’s state after a failed change and says it is unconfirmed', async () => {
	serve([{ ...consent, granted: false }]);
	vi.mocked(api.post).mockRejectedValueOnce(new Error('private detail'));
	render(Consents, { account: 7 });
	const journal = await toggle('Journal entries');
	await fireEvent.click(journal);
	expect((await screen.findAllByText(unconfirmed)).length).toBeGreaterThan(0);
	expect(journal.checked).toBe(false);
	expect(api.get).toHaveBeenCalledTimes(2);
	expect(screen.queryByText(/private detail/)).toBeNull();
	await fireEvent.click(journal);
	await waitFor(() => expect(journal.checked).toBe(true));
	await waitFor(() => expect(screen.queryAllByText(unconfirmed)).toHaveLength(0));
});

it('shows a change the server kept even when its answer got lost', async () => {
	const saved = serve([{ ...consent, granted: false }]);
	vi.mocked(api.post).mockImplementationOnce(async () => {
		Object.assign(saved[0], { granted: true, revision: 2 });
		throw new Error('timeout');
	});
	render(Consents, { account: 7 });
	const journal = await toggle('Journal entries');
	await fireEvent.click(journal);
	await screen.findAllByText(unconfirmed);
	expect(journal.checked).toBe(true);
});

it('never shows a guess when the consents cannot be read back', async () => {
	serve([{ ...consent, granted: false }]);
	render(Consents, { account: 7 });
	const journal = await toggle('Journal entries');
	vi.mocked(api.post).mockRejectedValueOnce(new Error('offline'));
	vi.mocked(api.get).mockRejectedValueOnce(new Error('offline'));
	await fireEvent.click(journal);
	await screen.findByText(unconfirmed);
	expect(screen.queryByRole('switch')).toBeNull();
	await fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
	expect((await toggle('Journal entries')).checked).toBe(false);
});

it('keeps a second press made while the first change is saving', async () => {
	const music = { source: 'device', purpose: 'music', granted: true, revision: 3 };
	serve([{ ...consent, granted: false }, music]);
	const answer = vi.mocked(api.post).getMockImplementation()!;
	const first = Promise.withResolvers<void>();
	vi.mocked(api.post).mockImplementationOnce(async (...args) => {
		await first.promise;
		return answer(...args);
	});
	render(Consents, { account: 7 });
	const journal = await toggle('Journal entries');
	const listening = await toggle('Apple Music');
	await fireEvent.click(journal);
	await fireEvent.click(listening);
	expect(journal.checked).toBe(true);
	expect(listening.checked).toBe(false);
	expect(api.post).toHaveBeenCalledOnce();
	first.resolve();
	await waitFor(() => expect(api.post).toHaveBeenCalledTimes(2));
	expect(api.post).toHaveBeenLastCalledWith(path, {
		...music,
		account_id: 7,
		granted: false,
		revision: 4
	});
	await waitFor(() => expect(listening.getAttribute('aria-busy')).toBeNull());
	expect([journal.checked, listening.checked]).toEqual([true, false]);
});

it('explains what Open-Meteo receives next to its consents', async () => {
	serve([{ source: 'open_meteo', purpose: 'air', granted: false, revision: 0 }]);
	render(Consents, { account: 7 });
	await toggle('Air and pollen');
	screen.getByText(/Consent alone sends nothing yet/);
	const details = screen.getByText('What Open-Meteo receives').closest('details')!;
	expect(details.open).toBe(false);
	within(details).getByText(
		/one degree of latitude.*IP address.*never receives account or journal/
	);
});

function serveTelegram(status: () => object) {
	vi.mocked(api.get).mockImplementation(async (route) => {
		if (route === path) return [consent, { ...consent, source: 'telegram' }];
		return status();
	});
}

it('offers Telegram pairing only under a granted consent', async () => {
	serve([consent, { ...consent, source: 'telegram', granted: false }]);
	render(Consents, { account: 7 });
	await toggle('Entries from Telegram');
	expect(screen.queryByText('Telegram connection')).toBeNull();
	expect(api.get).not.toHaveBeenCalledWith('/api/journal/telegram');
});

it('pairs, requests a safe menu and disconnects without sending journal text', async () => {
	let status = 'disconnected';
	serveTelegram(() => ({ status }));
	render(Consents, { account: 7 });
	vi.mocked(api.post).mockResolvedValueOnce({ status: 'pending' });
	await fireEvent.click(await screen.findByRole('button', { name: 'Connect Telegram' }));
	await screen.findByText(/Tap Połącz/);
	expect(screen.queryByText('Send energy question')).toBeNull();
	status = 'paired';
	await fireEvent.click(button('Refresh connection'));
	await screen.findByText('Send energy question');
	await waitFor(() => expect(button('Send energy question').hasAttribute('disabled')).toBe(false));
	vi.mocked(api.post).mockResolvedValueOnce({ status: 'paired' });
	await fireEvent.click(button('Send energy question'));
	await waitFor(() =>
		expect(toast).toHaveBeenCalledWith({
			title: 'Question sent',
			description: expect.stringContaining('Cofnij ocenę')
		})
	);
	vi.mocked(api.post).mockResolvedValueOnce({ status: 'disconnected' });
	await fireEvent.click(button('Disconnect Telegram'));
	await screen.findByText('Connect Telegram');
	expect(vi.mocked(api.post).mock.calls).toEqual(
		['pair', 'menu', 'disconnect'].map((action) => [
			'/api/journal/telegram',
			{ account_id: 7, action }
		])
	);
});

it.each([
	['pair', 'disconnected', 'Connect Telegram', 'pending'],
	['menu', 'paired', 'Send energy question', 'paired']
])('disconnects while a Telegram %s request is stalled', async (request, status, label, late) => {
	serveTelegram(() => ({ status }));
	const send = Promise.withResolvers<{ status: string }>();
	vi.mocked(api.post)
		.mockReturnValueOnce(send.promise)
		.mockResolvedValueOnce({ status: 'disconnected' });
	render(Consents, { account: 7 });
	(await screen.findByRole('button', { name: label })).click();
	await tick();
	button('Disconnect Telegram').click();
	await tick();
	expect(vi.mocked(api.post).mock.calls).toEqual(
		[request, 'disconnect'].map((action) => ['/api/journal/telegram', { account_id: 7, action }])
	);
	await screen.findByText(/Not connected\. The bot will send you a button/);
	send.resolve({ status: late });
	await send.promise;
	await tick();
	screen.getByText(/Not connected\. The bot will send you a button/);
	expect(button('Connect Telegram').hasAttribute('disabled')).toBe(false);
	expect(screen.queryByText(/Tap Połącz|Disconnect Telegram/)).toBeNull();
	expect(toast).not.toHaveBeenCalled();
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
	serveTelegram(() => state);
	render(Consents, { account: 7 });
	await fireEvent.click(await screen.findByText(/^Scheduled questions, off/));
	expect(api.post).not.toHaveBeenCalled();
	await fireEvent.input(screen.getByLabelText('Morning, before 11:00'), {
		target: { value: '08:15' }
	});
	await fireEvent.change(screen.getByLabelText('Daytime'), { target: { value: '2' } });
	await fireEvent.input(screen.getByLabelText('Evening, from 18:00'), {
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
	await waitFor(() => expect(toast).toHaveBeenLastCalledWith({ title: 'Schedule saved' }));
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
	await fireEvent.click(button('Turn off quick menu'));
	await waitFor(() => expect(toast).toHaveBeenLastCalledWith({ title: 'Quick menu turned off' }));
	expect(api.post).toHaveBeenLastCalledWith('/api/journal/telegram', {
		account_id: 7,
		action: 'hide',
		revision: 3
	});
	expect(screen.queryByText('Turn off quick menu')).toBeNull();
	await fireEvent.click(screen.getByLabelText('Pause questions and the quick menu'));
	vi.mocked(api.post).mockResolvedValueOnce({
		...state,
		revision: 5,
		schedule: { ...selected, paused: true }
	});
	await fireEvent.click(button('Save schedule'));
	await waitFor(() => expect(toast).toHaveBeenLastCalledWith({ title: 'Questions paused' }));
	expect(api.post).toHaveBeenLastCalledWith('/api/journal/telegram', {
		account_id: 7,
		action: 'schedule',
		revision: 4,
		schedule: { ...selected, paused: true }
	});
});

const reporting = { source: 'telegram', purpose: 'reporting', granted: false, revision: 0 };
const historySelect = () => screen.findByRole<HTMLSelectElement>('combobox');
const saveAll = () => button('Save “Include past ratings”');

it('stages Polish type-ahead without writing the intermediate or final choice', async () => {
	document.documentElement.lang = 'pl';
	const [saved] = serve([reporting]);
	render(Consents, { account: 7 });
	const choice = await historySelect();
	choice.focus();
	await fireEvent.change(choice, { target: { value: 'new' } });
	expect(document.activeElement).toBe(choice);
	expect(api.post).not.toHaveBeenCalled();
	button('Zapisz „Tylko od teraz”');
	await fireEvent.change(choice, { target: { value: 'all' } });
	expect(document.activeElement).toBe(choice);
	expect(choice.value).toBe('all');
	screen.getByText('Zapisano · Wyłączone');
	const confirm = button('Zapisz „Także wcześniejsze”');
	confirm.focus();
	expect(api.post).not.toHaveBeenCalled();
	expect(saved.granted).toBe(false);
	await fireEvent.click(confirm);
	await waitFor(() => expect(document.activeElement).toBe(choice));
	expect(api.post).toHaveBeenCalledExactlyOnceWith(path, {
		...reporting,
		account_id: 7,
		granted: true,
		history: 'all',
		revision: 1
	});
	expect(saved.history).toBe('all');
	expect(choice.value).toBe('all');
	expect(screen.queryByRole('button')).toBeNull();
});

it('confirms each reporting history and revocation separately', async () => {
	serve([reporting]);
	render(Consents, { account: 7 });
	const choice = await historySelect();
	expect(choice.value).toBe('off');
	async function confirm(value: string, revision: number) {
		await fireEvent.change(choice, { target: { value } });
		expect(api.post).toHaveBeenCalledTimes(revision - 1);
		await fireEvent.click(button(`Save “${choice.selectedOptions[0].text}”`));
		await waitFor(() => expect(screen.queryByRole('button')).toBeNull());
		expect(api.post).toHaveBeenNthCalledWith(revision, path, {
			...reporting,
			account_id: 7,
			revision,
			granted: value !== 'off',
			...(value === 'off' ? {} : { history: value })
		});
		expect(choice.value).toBe(value);
	}
	await confirm('new', 1);
	await confirm('all', 2);
	await confirm('off', 3);
	expect(api.post).toHaveBeenCalledTimes(3);
});

it('refreshes a conflict without retrying, then lets the user explicitly confirm again', async () => {
	const [saved] = serve([{ ...reporting, revision: 1 }]);
	render(Consents, { account: 7 });
	const choice = await historySelect();
	saved.revision = 3;
	await fireEvent.change(choice, { target: { value: 'all' } });
	saveAll().focus();
	await fireEvent.click(saveAll());
	await screen.findAllByText(unconfirmed);
	expect(document.activeElement).toBe(choice);
	const description = choice
		.getAttribute('aria-describedby')!
		.split(' ')
		.map((id) => document.getElementById(id)?.textContent)
		.join(' ');
	expect(description).toMatch(unconfirmed);
	expect(choice.value).toBe('off');
	expect(saved).toEqual({ ...reporting, revision: 3 });
	expect(api.post).toHaveBeenCalledExactlyOnceWith(path, expect.objectContaining({ revision: 2 }));
	await fireEvent.change(choice, { target: { value: 'all' } });
	expect(api.post).toHaveBeenCalledOnce();
	saveAll().focus();
	await fireEvent.click(saveAll());
	await waitFor(() => expect(document.activeElement).toBe(choice));
	expect(screen.queryAllByText(unconfirmed)).toHaveLength(0);
	expect(saved).toMatchObject({ history: 'all', granted: true, revision: 4 });
	expect(api.post).toHaveBeenCalledTimes(2);
});

it('keeps saved history on rejection and leaves focus where the user moved it', async () => {
	serve([{ ...reporting, granted: true, history: 'new', revision: 3 }, consent]);
	const response = Promise.withResolvers<void>();
	vi.mocked(api.post).mockReturnValueOnce(response.promise);
	render(Consents, { account: 7 });
	const choice = await historySelect();
	await fireEvent.change(choice, { target: { value: 'all' } });
	const confirm = saveAll();
	confirm.focus();
	await fireEvent.click(confirm);
	expect(document.activeElement).toBe(confirm);
	expect(confirm.getAttribute('aria-busy')).toBe('true');
	await fireEvent.click(confirm);
	const journal = await toggle('Journal entries');
	journal.focus();
	response.reject(new Error('offline'));
	await screen.findAllByText(unconfirmed);
	expect(choice.value).toBe('new');
	expect(document.activeElement).toBe(journal);
	expect(api.post).toHaveBeenCalledOnce();
});

it('discards an unsaved reporting choice on cancellation or account change', async () => {
	serve([reporting]);
	const { rerender } = render(Consents, { account: 7 });
	const choice = await historySelect();
	await fireEvent.change(choice, { target: { value: 'all' } });
	await fireEvent.change(choice, { target: { value: 'off' } });
	expect(screen.queryByRole('button')).toBeNull();
	await fireEvent.change(choice, { target: { value: 'all' } });
	saveAll();
	await rerender({ account: 8 });
	expect((await historySelect()).value).toBe('off');
	expect(screen.queryByRole('button')).toBeNull();
	expect(api.post).not.toHaveBeenCalled();
});
