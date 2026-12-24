import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { invalidateAll } from '$app/navigation';
import { api } from '$lib/apiClient';
import { stubDialogs } from '$lib/testDialogs';
import type { TreatmentEvent } from '$lib/types';
import Page from './+page.svelte';

const place = vi.hoisted(() => ({ url: new URL('https://example.test/treatments'), data: {} }));
vi.mock('$app/state', () => ({ page: place }));
vi.mock('$app/navigation', () => ({ invalidateAll: vi.fn() }));
vi.mock('$lib/apiClient', () => ({
	api: { get: vi.fn(), post: vi.fn() },
	ApiError: class extends Error {}
}));

beforeEach(stubDialogs);
afterEach(() => {
	cleanup();
	vi.resetAllMocks();
	place.url = new URL('https://example.test/treatments');
});

const start: TreatmentEvent = {
	id: 1,
	revision: 1,
	name: 'Synthetic',
	kind: 'start',
	effective_on: '2024-02-29',
	instructions: 'One tablet\nevery morning',
	document_id: null,
	recorded_at: '2024-03-01T08:00:00Z'
};
const change: TreatmentEvent = {
	...start,
	id: 2,
	revision: 2,
	kind: 'change',
	effective_on: null,
	instructions: 'Two tablets',
	document_id: 9
};
const data = {
	user: null,
	events: [start, change],
	documents: [{ id: 9, title: 'Synthetic letter' }]
};
const press = (name: string) => fireEvent.click(screen.getByRole('button', { name }));

it('adds an event with an unknown date and no document', async () => {
	place.url = new URL('https://example.test/treatments?add');
	vi.mocked(api.post).mockResolvedValue({ ...change, id: 3 });
	render(Page, { props: { data } });
	const form = screen.getByRole('dialog', { name: 'New event' }) as HTMLDialogElement;
	await fireEvent.input(screen.getByLabelText(/^Treatment name/), { target: { value: 'New' } });
	await fireEvent.click(screen.getByRole('radio', { name: 'Stop' }));
	await fireEvent.click(screen.getByLabelText('Date unknown'));
	await fireEvent.input(screen.getByLabelText('Recorded instructions'), {
		target: { value: 'Ended' }
	});
	await press('Save event');
	await waitFor(() =>
		expect(api.post).toHaveBeenCalledWith('/api/treatment-events', {
			revision: undefined,
			name: 'New',
			kind: 'stop',
			effective_on: null,
			instructions: 'Ended',
			document_id: null
		})
	);
	await waitFor(() => expect(form.open).toBe(false));
	expect(invalidateAll).toHaveBeenCalledOnce();
});

it('corrects an event against its current version and keeps its document', async () => {
	vi.mocked(api.post).mockResolvedValue(change);
	render(Page, { props: { data } });
	await press('Options · Synthetic, Date unknown');
	const row = screen.getByText('Two tablets').closest('li')!;
	await fireEvent.click(within(row).getByText('Correct event'));
	expect(screen.getByLabelText<HTMLInputElement>('Date unknown').checked).toBe(true);
	await fireEvent.input(screen.getByLabelText('Recorded instructions'), {
		target: { value: 'Three tablets' }
	});
	await press('Save correction');
	await waitFor(() =>
		expect(api.post).toHaveBeenCalledWith('/api/treatment-events/2/corrections', {
			revision: 2,
			name: 'Synthetic',
			kind: 'change',
			effective_on: null,
			instructions: 'Three tablets',
			document_id: 9
		})
	);
});

it('keeps the form open with a warning against saving twice when the answer is lost', async () => {
	place.url = new URL('https://example.test/treatments?add');
	vi.mocked(api.post).mockRejectedValue(new TypeError('Failed to fetch'));
	render(Page, { props: { data } });
	await fireEvent.input(screen.getByLabelText(/^Treatment name/), { target: { value: 'New' } });
	await fireEvent.click(screen.getByLabelText('Date unknown'));
	await fireEvent.input(screen.getByLabelText('Recorded instructions'), {
		target: { value: 'Text' }
	});
	await press('Save event');
	expect(await screen.findByText(/Check the timeline before retrying/)).toBeTruthy();
	expect(invalidateAll).not.toHaveBeenCalled();
});

it('reads earlier versions only when they are opened', async () => {
	vi.mocked(api.get).mockResolvedValue([
		{ ...change, revision: 1, instructions: 'Half a tablet' },
		change
	]);
	render(Page, { props: { data } });
	expect(api.get).not.toHaveBeenCalled();
	const versions = screen.getByText('Earlier versions').closest('details')!;
	versions.open = true;
	await fireEvent(versions, new Event('toggle'));
	expect(await screen.findByText('Half a tablet')).toBeTruthy();
	expect(api.get).toHaveBeenCalledExactlyOnceWith('/api/treatment-events/2/revisions');
	expect(within(versions).queryByText('Two tablets')).toBeNull();
});

it('narrows the timeline to chosen events and back', async () => {
	render(Page, { props: { data } });
	await press('Select events');
	await fireEvent.click(
		screen.getByRole('checkbox', { name: 'Select Synthetic, Start, 29 Feb 2024' })
	);
	await press('Show selected (1)');
	expect(screen.queryByText('Two tablets')).toBeNull();
	expect(screen.getByText(/One tablet/)).toBeTruthy();
	await press('Show all');
	expect(screen.getByText('Two tablets')).toBeTruthy();
});
