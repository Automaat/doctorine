import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import Editor from './Editor.svelte';
import type { Entry } from './journal';

vi.mock('$lib/apiClient', () => ({
	api: { get: vi.fn(), post: vi.fn() },
	ApiError: class extends Error {}
}));

afterEach(() => {
	cleanup();
	vi.resetAllMocks();
});

const seed: Entry = {
	source: 'doctorine',
	client_id: 'sample',
	revision: 0,
	kind: 'check_in',
	observed_at: '2026-02-01T22:30:00.123456-03:00'
};
function edit(changes: Partial<Entry> = {}, compact = false) {
	const close = vi.fn();
	render(Editor, {
		account: 7,
		initial: { ...seed, ...changes },
		sensitive: false,
		compact,
		close
	});
	return close;
}

const select = (name: string) => screen.getByLabelText(name) as HTMLSelectElement;
const choose = (name: string, value: string) =>
	fireEvent.change(select(name), { target: { value } });
const click = (name: string) => fireEvent.click(screen.getByRole('button', { name }));
const question = 'Czy udało się zacząć czynność?';
const enjoyment = 'Przyjemność po rozpoczęciu';

it('opens with three independent optional scales and skips the whole check-in without writing', async () => {
	const close = edit({ provenance: 'routine' }, true);
	const details = screen.getByText('Więcej pytań (opcjonalnie)').closest('details');
	expect(details?.open).toBe(false);
	for (const [label, low, high] of [
		['Energia', 'brak energii', 'bardzo dużo energii'],
		['Senność', 'brak senności', 'bardzo duża senność'],
		['Nastrój', 'bardzo zły nastrój', 'bardzo dobry nastrój']
	]) {
		const field = select(label);
		expect(field.closest('details')).toBeNull();
		expect(Array.from(field.options, (o) => o.text)).toEqual([
			'Pomiń',
			'1 · ' + low,
			'2',
			'3',
			'4',
			'5 · ' + high
		]);
		expect(field.selectedIndex).toBe(0);
	}
	expect(screen.queryByLabelText('Libido')).toBeNull();
	await choose('Energia', '5');
	await click('Pomiń wpis');
	expect(close).toHaveBeenCalledWith();
	expect(api.post).not.toHaveBeenCalled();
	expect(api.get).not.toHaveBeenCalled();
});

it.each(['no_attempt', 'no_opportunity'])(
	'records %s alone and clears stale enjoyment',
	async (value) => {
		edit({ provenance: 'routine' }, true);
		await fireEvent.click(screen.getByText('Więcej pytań (opcjonalnie)'));
		expect(screen.queryByLabelText(enjoyment)).toBeNull();
		await choose(question, 'attempted');
		await choose(enjoyment, '4');
		await choose(question, value);
		expect(screen.queryByLabelText(enjoyment)).toBeNull();
		expect(api.post).not.toHaveBeenCalled();
		await click('Zapisz wpis');
		expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
			account_id: 7,
			entry: {
				...seed,
				revision: 1,
				provenance: 'routine',
				activity_attempt: value
			}
		});
	}
);

it('preserves independent ratings, offset and precision through an explicit correction', async () => {
	const initial: Entry = {
		...seed,
		revision: 2,
		provenance: 'routine',
		activity_attempt: 'attempted',
		scores: {
			energy: 5,
			sleepiness: 5,
			interest: 1,
			desire_to_act: 4,
			initiation_difficulty: 5,
			pleasure: 1,
			morning_rest: 3
		}
	};
	edit(initial);
	for (const [name, high] of [
		['Zainteresowanie', 'bardzo duże zainteresowanie'],
		['Chęć działania', 'bardzo duża chęć'],
		['Trudność z rozpoczęciem', 'bardzo duża trudność'],
		[enjoyment, 'bardzo duża przyjemność'],
		['Poczucie wypoczęcia po przebudzeniu', 'pełne wypoczęcie']
	]) {
		expect(within(select(name)).getByText('5 · ' + high)).toBeTruthy();
	}
	await choose('Energia', '2');
	expect(api.post).not.toHaveBeenCalled();
	await click('Confirm entry');
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
		account_id: 7,
		entry: {
			...initial,
			revision: 3,
			scores: { ...initial.scores, energy: 2 }
		}
	});
});

it('never upgrades a legacy rating or its provenance when correcting it', async () => {
	const initial = { ...seed, revision: 1, scores: { pleasure: 3 } };
	edit(initial);
	expect(screen.queryByLabelText(enjoyment)).toBeNull();
	expect(select('Ogólna przyjemność (wcześniejsza skala)').value).toBe('3');
	await choose('Nastrój', '1');
	await click('Confirm entry');
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
		account_id: 7,
		entry: {
			...initial,
			revision: 2,
			scores: { pleasure: 3, mood: 1 }
		}
	});
});

it('keeps new questions and event kinds out of device corrections', () => {
	edit({ source: 'device', revision: 1, scores: { energy: 3 } });
	for (const field of ['Chęć działania', question, 'Libido', enjoyment])
		expect(screen.queryByLabelText(field)).toBeNull();
	for (const kind of ['rest', 'absorption', 'sleepiness', 'social_load'])
		expect(Array.from(select('Event').options, (o) => o.value)).not.toContain(kind);
});

it('records a brief spontaneous sleepiness event without borrowing intensity or duration', async () => {
	edit({ kind: 'focus', intensity: 4, ended_at: '2026-02-01T23:00:00-03:00' });
	await choose('Event', 'sleepiness');
	expect(select('Senność').selectedIndex).toBe(0);
	expect(screen.queryByLabelText(/Duration/)).toBeNull();
	await click('Confirm entry');
	expect(api.post).not.toHaveBeenCalled();
	await choose('Senność', '3');
	await click('Confirm entry');
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
		account_id: 7,
		entry: {
			...seed,
			revision: 1,
			kind: 'sleepiness',
			provenance: 'spontaneous',
			intensity: 3
		}
	});
});

it.each([undefined, 2])('leaves sleepiness with only the new intensity (%s)', async (answer) => {
	edit({ kind: 'sleepiness' });
	await choose('Senność', '5');
	await choose('Event', 'social_load');
	expect(select('Nasilenie').selectedIndex).toBe(0);
	if (answer) await choose('Nasilenie', String(answer));
	await click('Confirm entry');
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
		account_id: 7,
		entry: {
			...seed,
			revision: 1,
			kind: 'social_load',
			provenance: 'spontaneous',
			...(answer ? { intensity: answer } : {})
		}
	});
});

it.each(['rest', 'absorption'])(
	'requires a period for %s instead of inferring it from a rating',
	async (kind) => {
		edit();
		await choose('Event', kind);
		const duration = screen.getByLabelText(/Duration in minutes/) as HTMLInputElement;
		expect(duration.checkValidity()).toBe(false);
		await fireEvent.input(duration, { target: { value: '30' } });
		await click('Confirm entry');
		expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
			account_id: 7,
			entry: {
				...seed,
				revision: 1,
				kind,
				provenance: 'spontaneous',
				ended_at: '2026-02-01T23:00:00.123456-03:00'
			}
		});
	}
);
