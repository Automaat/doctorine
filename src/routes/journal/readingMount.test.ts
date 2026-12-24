import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { api } from '$lib/apiClient';
import { stubDialogs } from '$lib/testDialogs';
import Page from './+page.svelte';
import { choose } from './testing';

vi.mock('$lib/apiClient', () => ({
	api: { get: vi.fn(), post: vi.fn() },
	ApiError: class extends Error {}
}));

beforeEach(stubDialogs);
afterEach(() => {
	cleanup();
	vi.resetAllMocks();
	vi.useRealTimers();
});

const user = { id: 1, username: 'test', name: 'Test', isAdmin: false };
const reading = { source: 'device', purpose: 'reading', revision: 1, granted: true };
const show = 'Show reading time';
const reads = () =>
	vi.mocked(api.get).mock.calls.filter(([, options]) => options?.query?.family === 'reading');

it('waits for the journal to settle and places idle Reading after Jellyfin films', async () => {
	const entries = Promise.withResolvers<never[]>();
	vi.mocked(api.get)
		.mockResolvedValueOnce([
			{ source: 'doctorine', purpose: 'journal', revision: 1, granted: true },
			reading,
			...['photography', 'movies', 'music'].map((purpose) => ({ ...reading, purpose }))
		])
		.mockReturnValueOnce(entries.promise)
		.mockResolvedValue([]);
	render(Page, { data: { user } });
	const skip = await screen.findByRole('button', { name: 'Skip' });
	expect(screen.queryByText(show)).toBeNull();
	await fireEvent.click(skip);
	await screen.findByText('Loading the journal…');
	expect(screen.queryByText(show)).toBeNull();
	entries.resolve([]);
	await screen.findByText('No Lightroom totals for this day');
	const panels = screen.getAllByText(/^(Apple Music|Jellyfin films|Reading|Photography)$/);
	expect(panels.map((panel) => panel.textContent?.trim())).toEqual([
		'Apple Music',
		'Jellyfin films',
		'Reading',
		'Photography'
	]);
	expect(reads()).toHaveLength(0);
	await fireEvent.click(screen.getByRole('button', { name: show }));
	await screen.findByText('No reading record for this day.');
	expect(reads()).toHaveLength(1);
	await choose('Add entry', 'How I feel');
	expect(screen.queryByText('Reading')).toBeNull();
	expect(reads()[0][1]?.signal?.aborted).toBe(true);
	expect(api.post).not.toHaveBeenCalled();
});

it('keeps revoked reading history browsable and resets to idle for each day and owner', async () => {
	vi.useFakeTimers({ toFake: ['Date'] });
	vi.setSystemTime(new Date('2026-03-16T12:00:00'));
	const day = '2026-03-15';
	vi.mocked(api.get).mockImplementation(async (path, options) => {
		if (path === '/api/consents') return [{ ...reading, granted: false, revision: 2 }];
		if (options?.query?.family === 'reading' && options.query.to === day)
			return [{ family: 'reading', day, revision: 1, values: { reading_seconds: 130 } }];
		return [];
	});
	const view = render(Page, { data: { user } });
	await screen.findByText('Reading access is off. Saved history remains available.');
	expect(reads()).toHaveLength(0);
	await fireEvent.click(screen.getByRole('button', { name: show }));
	await screen.findByText('No reading record for this day.');
	const date = screen.getByLabelText('Journal day');
	await fireEvent.change(date, { target: { value: day } });
	await fireEvent.blur(date);
	const history = await screen.findByRole('button', { name: show });
	expect(reads()).toHaveLength(1);
	expect(reads()[0][1]?.signal?.aborted).toBe(true);
	await fireEvent.click(history);
	await screen.findByText('2 min 10 s');
	expect(reads()[1][0]).toBe('/api/sync/aggregates');
	expect(reads()[1][1]?.query).toEqual({
		family: 'reading',
		from: '2026-03-09',
		to: day,
		account_id: user.id
	});

	await view.rerender({ data: { user: { ...user, id: 8 } } });
	const next = await screen.findByRole('button', { name: show });
	expect(screen.queryByText('2 min 10 s')).toBeNull();
	expect(reads()).toHaveLength(2);
	expect(reads()[1][1]?.signal?.aborted).toBe(true);
	await fireEvent.click(next);
	await screen.findByText('No reading record for this day.');
	expect(reads()).toHaveLength(3);
	expect(reads()[2][1]?.query?.account_id).toBe(8);
	expect(api.post).not.toHaveBeenCalled();
});

it('leaves browsing off when device reading has never been enabled', async () => {
	vi.mocked(api.get)
		.mockResolvedValueOnce([
			{ ...reading, revision: 0, granted: false },
			{ ...reading, source: 'other' }
		])
		.mockResolvedValue([]);
	render(Page, { data: { user } });
	await screen.findByText('The journal is off');
	expect(screen.queryByLabelText('Journal day')).toBeNull();
	expect(screen.queryByText(show)).toBeNull();
	expect(reads()).toHaveLength(0);
	expect(api.post).not.toHaveBeenCalled();
});
