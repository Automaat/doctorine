import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { tick } from 'svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api, ApiError } from '$lib/apiClient';
import Telegram from './Telegram.svelte';

vi.mock('$lib/api', () => ({ resolveApiUrl: () => '' }));

const path = '/api/journal/telegram';
const schedule = {
	morning: '08:00',
	daytime: 1,
	evening: '',
	quiet_start: '22:00',
	quiet_end: '07:00',
	paused: false
};
const paired = { status: 'paired', revision: 3, timezone: 'UTC', shortcut: true, schedule };
const draft = { ...schedule, morning: '09:15', paused: true };
const refresh = 'Refresh connection';
const click = (name: string) => fireEvent.click(screen.getByRole('button', { name }));
const morning = () => screen.getByLabelText<HTMLInputElement>('Morning, before 11:00');
const pause = () => screen.getByLabelText<HTMLInputElement>('Pause questions and the quick menu');
const custom = () => screen.getByLabelText<HTMLInputElement>(/Your own hours/);
const start = () => screen.getByLabelText<HTMLInputElement>('Not before');
const end = () => screen.getByLabelText<HTMLInputElement>('Before');
const standing = () => screen.getByText(/^Scheduled questions, /).textContent;
const windowTimes = { start: '12:45', end: '15:45' };

afterEach(() => {
	cleanup();
	vi.restoreAllMocks();
});

async function edit() {
	vi.spyOn(api, 'get').mockResolvedValue(paired);
	vi.spyOn(api, 'post').mockRejectedValue(new Error('Unexpected request'));
	const view = render(Telegram, { account: 7, disabled: false, refresh: vi.fn() });
	await fireEvent.click(await screen.findByText(/^Scheduled questions, /));
	await fireEvent.input(morning(), { target: { value: draft.morning } });
	await fireEvent.click(pause());
	return view;
}

it('opts into a single reminder only on save and shows the saved choice', async () => {
	await edit();
	const reminder = () => screen.getByLabelText<HTMLInputElement>(/Remind me once/);
	expect(reminder().checked).toBe(false);
	await fireEvent.click(reminder());
	expect(api.post).not.toHaveBeenCalled();
	const saved = { ...draft, daytime_reminder: true };
	vi.mocked(api.post).mockResolvedValueOnce({ ...paired, revision: 4, schedule: saved });
	await click('Save schedule');
	expect(api.post).toHaveBeenCalledWith(path, {
		account_id: 7,
		action: 'schedule',
		revision: 3,
		schedule: saved
	});
	expect(reminder().checked).toBe(true);
});

it('validates a blank custom range and keeps the draft until saved at the current revision', async () => {
	await edit();
	expect(custom().checked).toBe(false);
	await fireEvent.click(custom());
	const save = screen.getByRole<HTMLButtonElement>('button', { name: 'Save schedule' });
	expect(start().value).toBe('');
	expect(end().value).toBe('');
	expect(save.disabled).toBe(true);
	await fireEvent.input(start(), { target: { value: windowTimes.start } });
	async function invalidEnd(value: string) {
		await fireEvent.input(end(), { target: { value } });
		expect(save.disabled).toBe(true);
	}
	await invalidEnd('');
	await invalidEnd('12:44');
	await invalidEnd('12:45');
	await invalidEnd('18:01');
	await invalidEnd('15:45:05');
	await fireEvent.input(end(), { target: { value: windowTimes.end } });
	expect(save.disabled).toBe(false);
	await click(refresh);
	vi.mocked(api.post).mockResolvedValueOnce({ ...paired, revision: 4, shortcut: false });
	await click('Turn off quick menu');
	expect(start().value).toBe(windowTimes.start);
	expect(end().value).toBe(windowTimes.end);
	const saved = { ...draft, daytime_window: windowTimes };
	vi.mocked(api.post).mockResolvedValueOnce({ ...paired, revision: 5, schedule: saved });
	await click('Save schedule');
	expect(api.post).toHaveBeenLastCalledWith(path, {
		account_id: 7,
		action: 'schedule',
		revision: 4,
		schedule: saved
	});
	await fireEvent.click(custom());
	vi.mocked(api.post).mockResolvedValueOnce({ ...paired, revision: 6, schedule: draft });
	await click('Save schedule');
	expect(api.post).toHaveBeenLastCalledWith(path, {
		account_id: 7,
		action: 'schedule',
		revision: 5,
		schedule: { ...draft, daytime_window: null }
	});
	expect(custom().checked).toBe(false);
});

it('replaces stale range drafts when a shortcut response changes only the saved window', async () => {
	await edit();
	const saved = { ...schedule, daytime_window: windowTimes };
	vi.mocked(api.get).mockResolvedValueOnce({ ...paired, revision: 4, schedule: saved });
	await click(refresh);
	await fireEvent.input(start(), { target: { value: '12:00' } });
	vi.mocked(api.post).mockResolvedValueOnce({
		...paired,
		revision: 5,
		schedule: { ...saved, daytime_window: { ...windowTimes, end: '17:00' } }
	});
	await click('Send quick menu');
	expect(start().value).toBe(windowTimes.start);
	expect(end().value).toBe('17:00');
	expect(screen.queryByText(/removes your own daytime hours/)).toBeNull();
	await fireEvent.change(screen.getByLabelText('Daytime'), { target: { value: '0' } });
	expect(screen.getByText(/removes your own daytime hours/)).toBeTruthy();
	await fireEvent.change(screen.getByLabelText('Daytime'), { target: { value: '2' } });
	expect(screen.getByText(/removes your own daytime hours/)).toBeTruthy();
	expect(screen.queryByLabelText('Not before')).toBeNull();
	await click('Save schedule');
	expect(api.post).toHaveBeenLastCalledWith(path, {
		account_id: 7,
		action: 'schedule',
		revision: 5,
		schedule: { ...schedule, daytime: 2, daytime_window: null }
	});
});

it.each([
	['Send energy question', 'menu', 3],
	['Send quick menu', 'quick', 4],
	['Turn off quick menu', 'hide', 4],
	[refresh, undefined, 3]
] as const)(
	'keeps unsaved pause and time across %s until explicit save',
	async (label, action, revision) => {
		await edit();
		const result = { ...paired, revision, shortcut: action !== 'hide' };
		if (action) vi.mocked(api.post).mockResolvedValueOnce(result);
		await click(label);
		if (action) {
			expect(api.post).toHaveBeenCalledExactlyOnceWith(path, {
				account_id: 7,
				action,
				...(action === 'hide' ? { revision: 3 } : {})
			});
		} else {
			expect(api.get).toHaveBeenCalledTimes(2);
			expect(api.post).not.toHaveBeenCalled();
		}
		expect(morning().value).toBe(draft.morning);
		expect(pause().checked).toBe(true);
		expect(standing()).toContain('on, ');
		vi.mocked(api.post).mockResolvedValueOnce({
			...result,
			revision: revision + 1,
			schedule: draft
		});
		await click('Save schedule');
		expect(api.post).toHaveBeenLastCalledWith(path, {
			account_id: 7,
			action: 'schedule',
			revision,
			schedule: draft
		});
		expect(standing()).toContain('paused');
	}
);

it.each([
	[refresh, 4, schedule.morning],
	['Send energy question', 4, '10:00'],
	['Send quick menu', 5, schedule.morning],
	['Send quick menu', 4, '10:00']
] as const)(
	'loads the stored schedule after an unexpected change via %s (revision %i, morning %s)',
	async (label, revision, time) => {
		await edit();
		const updated = { ...schedule, morning: time };
		const result = { ...paired, schedule: updated, revision };
		if (label === refresh) vi.mocked(api.get).mockResolvedValueOnce(result);
		else vi.mocked(api.post).mockResolvedValueOnce(result);
		await click(label);
		expect(morning().value).toBe(time);
		expect(pause().checked).toBe(false);
		vi.mocked(api.post).mockResolvedValueOnce({ ...result, revision: revision + 1 });
		await click('Save schedule');
		expect(api.post).toHaveBeenLastCalledWith(path, {
			account_id: 7,
			action: 'schedule',
			schedule: updated,
			revision
		});
	}
);

it('retains a failed draft for retry and recovers from a revision conflict on refresh', async () => {
	await edit();
	vi.mocked(api.post)
		.mockRejectedValueOnce(new Error('Offline'))
		.mockRejectedValueOnce(new ApiError(409, 'Revision conflict'));
	await click('Save schedule');
	await click(refresh);
	expect(morning().value).toBe(draft.morning);
	expect(pause().checked).toBe(true);
	await click('Save schedule');
	expect(api.post).toHaveBeenNthCalledWith(2, path, {
		account_id: 7,
		action: 'schedule',
		revision: 3,
		schedule: draft
	});
	expect(screen.getByText(/Refresh to check/)).toBeTruthy();
	vi.mocked(api.get).mockResolvedValueOnce({
		...paired,
		revision: 4,
		schedule: { ...schedule, morning: '07:30' }
	});
	await click(refresh);
	expect(morning().value).toBe('07:30');
	expect(pause().checked).toBe(false);
	expect(screen.queryByText(/Refresh to check/)).toBeNull();
});

it('clears the draft on disconnect, even if the same revision appears again', async () => {
	await edit();
	vi.mocked(api.post).mockResolvedValueOnce({ status: 'disconnected' });
	await click('Disconnect Telegram');
	expect(screen.queryByText(/^Scheduled questions, /)).toBeNull();
	await click(refresh);
	expect(morning().value).toBe(schedule.morning);
	expect(pause().checked).toBe(false);
});

it('clears edits on account change and ignores the previous account’s late response', async () => {
	const { rerender } = await edit();
	const late = Promise.withResolvers<typeof paired>();
	vi.mocked(api.post).mockReturnValueOnce(late.promise);
	await click('Send energy question');
	await rerender({ account: 8 });
	await screen.findByText(/^Scheduled questions, /);
	expect(morning().value).toBe(schedule.morning);
	expect(pause().checked).toBe(false);
	late.resolve({ ...paired, revision: 4, schedule: draft });
	await late.promise;
	await tick();
	expect(morning().value).toBe(schedule.morning);
	expect(pause().checked).toBe(false);
});

it('opts in to earlier delivery without changing the fallback hour', async () => {
	await edit();
	const box = screen.getByLabelText<HTMLInputElement>(/Ask earlier after waking/);
	expect(box.checked).toBe(false);
	await fireEvent.click(box);
	const saved = { ...draft, after_wake: true };
	vi.mocked(api.post).mockResolvedValueOnce({ ...paired, revision: 4, schedule: saved });
	await click('Save schedule');
	expect(api.post).toHaveBeenLastCalledWith(path, {
		account_id: 7,
		action: 'schedule',
		revision: 3,
		schedule: saved
	});
});

const awake = 'I’m awake';
const manual = {
	...paired,
	schedule: { ...schedule, manual_wake: true },
	wake: { status: 'available', day: '2026-01-02' }
};

it('enables the wake button separately from automatic timing, only after saving', async () => {
	await edit();
	await fireEvent.click(pause());
	const box = screen.getByLabelText<HTMLInputElement>(/Show the “I’m awake” button/);
	expect(box.checked).toBe(false);
	await fireEvent.click(box);
	expect(screen.queryByRole('button', { name: awake })).toBeNull();
	const saved = { ...manual.schedule, morning: draft.morning };
	vi.mocked(api.post).mockResolvedValueOnce({ ...manual, revision: 4, schedule: saved });
	await click('Save schedule');
	expect(api.post).toHaveBeenLastCalledWith(path, {
		account_id: 7,
		action: 'schedule',
		revision: 3,
		schedule: saved
	});
	expect(screen.getByRole<HTMLButtonElement>('button', { name: awake }).disabled).toBe(false);
});

it('queues the displayed day once, preserves edits and shows the server status', async () => {
	vi.spyOn(api, 'get').mockResolvedValue(manual);
	const pending = Promise.withResolvers<unknown>();
	vi.spyOn(api, 'post').mockReturnValueOnce(pending.promise);
	render(Telegram, { account: 7, disabled: false, refresh: vi.fn() });
	await fireEvent.click(await screen.findByText(/^Scheduled questions, /));
	await fireEvent.input(morning(), { target: { value: draft.morning } });
	const button = () => screen.getByRole<HTMLButtonElement>('button', { name: awake });
	await click(awake);
	expect(button().disabled).toBe(true);
	expect(api.post).toHaveBeenCalledExactlyOnceWith(path, {
		account_id: 7,
		action: 'wake',
		revision: 3,
		wake_day: '2026-01-02'
	});
	pending.resolve({ ...manual, wake: { status: 'pending' } });
	await screen.findByText(/Request queued/);
	expect(button().disabled).toBe(true);
	expect(morning().value).toBe(draft.morning);
	vi.mocked(api.get).mockResolvedValueOnce({ ...manual, wake: { status: 'attempted' } });
	await click(refresh);
	expect(screen.getByText(/already attempted/)).toBeTruthy();
	expect(button().disabled).toBe(true);
});

it('explains a conflicting wake request in Polish without automatic retries', async () => {
	document.documentElement.lang = 'pl';
	vi.spyOn(api, 'get').mockResolvedValue(manual);
	vi.spyOn(api, 'post').mockRejectedValue(new ApiError(409, 'Conflict'));
	render(Telegram, { account: 7, disabled: false, refresh: vi.fn() });
	await fireEvent.click(await screen.findByRole('button', { name: 'Już wstałem' }));
	expect(screen.getByText(/Odśwież połączenie, aby sprawdzić stan ankiety/)).toBeTruthy();
	expect(api.post).toHaveBeenCalledTimes(1);
});

it('adds only the optional weekly link to an existing evening schedule', async () => {
	const saved = {
		...schedule,
		evening: '20:30',
		manual_wake: true,
		after_wake: true,
		daytime_window: windowTimes
	};
	vi.spyOn(api, 'get').mockResolvedValue({ ...paired, evening_link: true, schedule: saved });
	const post = vi.spyOn(api, 'post').mockResolvedValue({
		...paired,
		revision: 4,
		evening_link: true,
		schedule: { ...saved, weekly_link: true }
	});
	render(Telegram, { account: 7, disabled: false, refresh: vi.fn() });
	await fireEvent.click(await screen.findByText(/^Scheduled questions, /));
	const toggle = screen.getByLabelText<HTMLInputElement>(/Add a weekly button/);
	expect(toggle.checked).toBe(false);
	await fireEvent.click(toggle);
	expect(post).not.toHaveBeenCalled();
	await click('Save schedule');
	expect(post.mock.calls[0]?.[1]).toEqual({
		account_id: 7,
		action: 'schedule',
		revision: 3,
		schedule: { ...saved, weekly_link: true }
	});
	expect(toggle.checked).toBe(true);
});
