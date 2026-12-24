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

const user = { id: 7, username: 'test', name: 'Test', isAdmin: false };
const nutrition = { source: 'device', purpose: 'nutrition', revision: 1, granted: true };
const show = 'Show dietary totals';
const reads = () =>
	vi.mocked(api.get).mock.calls.filter(([, options]) => options?.query?.family === 'nutrition');
const click = async (name: string) => fireEvent.click(await screen.findByRole('button', { name }));
const upload = vi.fn<typeof fetch>();

beforeEach(() => {
	stubDialogs();
	vi.stubGlobal('fetch', upload);
});
afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
	vi.useRealTimers();
	vi.resetAllMocks();
});

it('shows Diet after Reading when idle and waits for a deliberate read', async () => {
	const entries = Promise.withResolvers<never[]>();
	vi.mocked(api.get).mockImplementation(async (path) => {
		if (path === '/api/consents')
			return [
				{ source: 'doctorine', purpose: 'journal', revision: 1, granted: true },
				{ ...nutrition, purpose: 'movies' },
				{ ...nutrition, purpose: 'reading' },
				nutrition
			];
		if (path === '/api/journal') return entries.promise;
		return [];
	});
	render(Page, { data: { user } });
	const skip = await screen.findByRole('button', { name: 'Skip' });
	expect(screen.queryByText(show)).toBeNull();
	await fireEvent.click(skip);
	await screen.findByText('Loading the journal…');
	expect(screen.queryByText(show)).toBeNull();
	entries.resolve([]);
	await screen.findByText(show);
	const reading = screen.getByRole('heading', { name: /reading/i });
	const diet = screen.getByRole('heading', { name: 'Diet' });
	expect(reading.compareDocumentPosition(diet) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
	expect(reads()).toHaveLength(0);
	await click(show);
	await screen.findByText('No dietary totals saved.');
	screen.getByLabelText(/Preview servings/);
	expect(reads()).toHaveLength(1);
	await choose('Add entry', 'How I feel');
	expect(screen.queryByLabelText(/Preview servings/)).toBeNull();
	expect(reads()[0][1]?.signal?.aborted).toBe(true);
	expect(api.post).not.toHaveBeenCalled();
	expect(upload).not.toHaveBeenCalled();
});

it('keeps revoked diet history read-only across journal days and owners', async () => {
	vi.useFakeTimers({ toFake: ['Date'] });
	vi.setSystemTime(new Date('2026-03-16T12:00:00'));
	const day = '2026-03-15';
	const history = { ...nutrition, granted: false, revision: 2 };
	vi.mocked(api.get).mockImplementation(async (path, options) => {
		if (path === '/api/consents') return [history];
		const query = options?.query;
		if (path === '/api/sync/aggregates' && query?.account_id === user.id && query.from === day)
			return [
				{
					family: 'nutrition',
					day,
					revision: 1,
					offset_minutes: 0,
					coverage: 'partial',
					values: { energy_kcal: 230, calcium_mg: 0 }
				}
			];
		return [];
	});
	const view = render(Page, { data: { user } });
	await screen.findByText('The journal is off');
	await screen.findByText(show);
	expect(api.get).toHaveBeenCalledTimes(2);
	await click(show);
	await screen.findByText('No dietary totals saved.');
	await click('Previous day');
	await screen.findByText(show);
	expect(reads()).toHaveLength(1);
	expect(reads()[0][1]?.signal?.aborted).toBe(true);
	await click(show);
	await screen.findByText('230 kcal');
	screen.getByText('0 mg');
	expect(reads()[1][1]?.query).toEqual({ account_id: 7, family: 'nutrition', from: day, to: day });
	expect(screen.queryByLabelText(/Preview servings/)).toBeNull();
	expect(screen.queryByText('Review import')).toBeNull();

	await view.rerender({ data: { user: { ...user, id: 8 } } });
	await screen.findByText(show);
	expect(reads()[1][1]?.signal?.aborted).toBe(true);
	expect(screen.queryByText('230 kcal')).toBeNull();
	expect(reads()).toHaveLength(2);
	await click(show);
	await screen.findByText('No dietary totals saved.');
	expect(reads()[2][1]?.query).toEqual({
		account_id: 8,
		family: 'nutrition',
		from: '2026-03-16',
		to: '2026-03-16'
	});
	expect(api.post).not.toHaveBeenCalled();
	expect(upload).not.toHaveBeenCalled();
});

it('leaves an empty journal idle without a prior device nutrition grant', async () => {
	vi.mocked(api.get)
		.mockResolvedValueOnce([
			{ ...nutrition, source: 'other' },
			{ ...nutrition, purpose: 'healthkit_steps' },
			{ ...nutrition, granted: false, revision: 0 }
		])
		.mockResolvedValue([]);
	render(Page, { data: { user } });
	await screen.findByText('The journal is off');
	expect(screen.queryByLabelText('Journal day')).toBeNull();
	expect(screen.queryByText(show)).toBeNull();
	expect(api.get).toHaveBeenCalledTimes(2);
	expect(api.post).not.toHaveBeenCalled();
	expect(upload).not.toHaveBeenCalled();
});
