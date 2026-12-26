import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import Editor from './Editor.svelte';
import type { Entry } from './journal';
import { stubDialogs } from '$lib/testDialogs';
import { rate, rated } from './testing';

vi.mock('$lib/apiClient', () => ({
	api: { get: vi.fn(), post: vi.fn() },
	ApiError: class extends Error {}
}));

beforeEach(stubDialogs);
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
const scale = (name: string) => screen.queryByRole('radiogroup', { name });
const question = 'Did you manage to start an activity?';
const enjoyment = 'Enjoyment after starting';

it('opens with three independent optional scales and skips the whole check-in without writing', async () => {
	const close = edit({ provenance: 'routine' }, true);
	expect(screen.getByText('More questions').closest('details')?.open).toBe(false);
	for (const [label, low, high] of [
		['Energy', 'no energy', 'a lot of energy'],
		['Sleepiness', 'not sleepy', 'very sleepy'],
		['Mood', 'very bad', 'very good']
	]) {
		const field = scale(label);
		expect(field?.closest('details')).toBeNull();
		const steps = within(field as HTMLElement).getAllByRole('radio');
		expect(steps.map((step) => step.getAttribute('aria-label'))).toEqual([
			'1, ' + low,
			'2',
			'3',
			'4',
			'5, ' + high
		]);
		expect(rated(label)).toBeUndefined();
	}
	expect(scale('Libido')).toBeNull();
	await rate('Energy', 5);
	await click('Skip');
	expect(close).toHaveBeenCalledWith();
	expect(api.post).not.toHaveBeenCalled();
	expect(api.get).not.toHaveBeenCalled();
});

it('saves a check-in after one tap per rating and lets an answer be taken back', async () => {
	const saved = { ...seed, day: '2026-02-01' };
	vi.mocked(api.post).mockResolvedValue(saved);
	const close = edit({ provenance: 'routine' }, true);
	expect(screen.queryByRole('button', { name: 'Clear: Mood' })).toBeNull();
	await rate('Energy', 4);
	await rate('Sleepiness', 2);
	await rate('Mood', 5);
	await click('Clear: Mood');
	expect(rated('Mood')).toBeUndefined();
	expect(document.activeElement).toBe(
		within(scale('Mood') as HTMLElement).getAllByRole('radio')[0]
	);
	await click('Save');
	await waitFor(() => expect(close).toHaveBeenCalledExactlyOnceWith(saved));
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
		account_id: 7,
		entry: {
			...seed,
			revision: 1,
			provenance: 'routine',
			scores: { energy: 4, sleepiness: 2 }
		}
	});
});

it('reads both ends of a scale in Polish', () => {
	document.documentElement.lang = 'pl';
	edit({ provenance: 'routine' }, true);
	const steps = within(scale('Energia') as HTMLElement).getAllByRole('radio');
	expect(steps[0].getAttribute('aria-label')).toBe('1, brak energii');
	expect(steps[4].getAttribute('aria-label')).toBe('5, bardzo dużo energii');
	expect(screen.getByRole('button', { name: 'Zapisz' })).toBeTruthy();
});

it('names a bad offset next to its field and keeps the answers', async () => {
	edit({ provenance: 'routine' }, true);
	await rate('Energy', 3);
	await fireEvent.input(screen.getByLabelText('UTC offset'), { target: { value: '+15' } });
	await click('Save');
	await screen.findByText(/Check the date, the time and the UTC offset/);
	expect(screen.getByLabelText('UTC offset').closest('details')?.open).toBe(true);
	expect(rated('Energy')).toBe(3);
	expect(api.post).not.toHaveBeenCalled();
});

it.each(['no_attempt', 'no_opportunity'])(
	'records %s alone and clears stale enjoyment',
	async (value) => {
		edit({ provenance: 'routine' }, true);
		expect(scale(enjoyment)).toBeNull();
		await choose(question, 'attempted');
		await rate(enjoyment, 4);
		await choose(question, value);
		expect(scale(enjoyment)).toBeNull();
		expect(api.post).not.toHaveBeenCalled();
		await click('Save');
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
		['Interest', 'very high'],
		['Drive to act', 'a lot of drive'],
		['Difficulty getting started', 'very difficult'],
		[enjoyment, 'a lot of enjoyment'],
		['Rested on waking', 'fully rested']
	]) {
		expect(
			within(scale(name) as HTMLElement).getByRole('radio', { name: '5, ' + high })
		).toBeTruthy();
	}
	await rate('Energy', 2);
	expect(api.post).not.toHaveBeenCalled();
	await click('Save entry');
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
	expect(scale(enjoyment)).toBeNull();
	expect(rated('General enjoyment (older scale)')).toBe(3);
	await rate('Mood', 1);
	await click('Save entry');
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
	for (const field of ['Drive to act', 'Libido', enjoyment]) expect(scale(field)).toBeNull();
	expect(screen.queryByLabelText(question)).toBeNull();
	for (const kind of ['rest', 'absorption', 'sleepiness', 'social_load', 'yawning'])
		expect(Array.from(select('Entry type').options, (o) => o.value)).not.toContain(kind);
});

it('saves a single check-in answer without filling skipped scales', async () => {
	edit({ provenance: 'routine' }, true);
	await rate('Sleepiness', 2);
	await click('Save');
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
		account_id: 7,
		entry: { ...seed, revision: 1, provenance: 'routine', scores: { sleepiness: 2 } }
	});
});

it('keeps only explicit sleepiness when changing to a body signal', async () => {
	edit({ scores: { mood: 5, sleepiness: 3 } });
	await choose('Entry type', 'yawning');
	expect(rated('Sleepiness')).toBeUndefined();
	await rate('Sleepiness', 1);
	await click('Save entry');
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
		account_id: 7,
		entry: {
			...seed,
			kind: 'yawning',
			revision: 1,
			provenance: 'spontaneous',
			scores: { sleepiness: 1 }
		}
	});
});

it('allows a correction to remove a rating without removing the signal', async () => {
	edit({ kind: 'yawning', revision: 1, provenance: 'spontaneous', scores: { sleepiness: 3 } });
	expect(rated('Sleepiness')).toBe(3);
	await click('Clear: Sleepiness');
	await click('Save entry');
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
		account_id: 7,
		entry: { ...seed, kind: 'yawning', revision: 2, provenance: 'spontaneous' }
	});
});

it('records a brief spontaneous sleepiness event without borrowing intensity or duration', async () => {
	edit({ kind: 'focus', intensity: 4, ended_at: '2026-02-01T23:00:00-03:00' });
	await choose('Entry type', 'sleepiness');
	expect(rated('Sleepiness')).toBeUndefined();
	expect(screen.queryByLabelText(/Duration/)).toBeNull();
	await click('Save entry');
	expect(api.post).not.toHaveBeenCalled();
	await rate('Sleepiness', 3);
	await click('Save entry');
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
	await rate('Sleepiness', 5);
	await choose('Entry type', 'social_load');
	expect(rated('Intensity')).toBeUndefined();
	if (answer) await rate('Intensity', answer);
	await click('Save entry');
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
		await choose('Entry type', kind);
		const duration = screen.getByLabelText('Duration in minutes') as HTMLInputElement;
		expect(duration.checkValidity()).toBe(false);
		await fireEvent.input(duration, { target: { value: '30' } });
		await click('Save entry');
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

it('records a single morning answer even when it is false', async () => {
	edit({ morning: {} });
	const fog = select('Brain fog?');
	expect(fog.selectedIndex).toBe(0);
	fog.selectedIndex = 2;
	await fireEvent.change(fog);
	await click('Save entry');
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
		account_id: 7,
		entry: { ...seed, revision: 1, morning: { fog: false } }
	});
});

it('preserves zero snoozes and corrects one rating in a morning entry', async () => {
	const morning = { wake: 'natural' as const, snoozes: 0, awakenings: false, awake_minutes: 12 };
	edit({ morning, revision: 1 });
	await rate('Difficulty getting out of bed', 4);
	await click('Save entry');
	expect(api.post).toHaveBeenCalledExactlyOnceWith('/api/journal', {
		account_id: 7,
		entry: { ...seed, revision: 2, morning, scores: { getting_up: 4 } }
	});
});
