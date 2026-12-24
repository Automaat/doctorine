import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Illness } from '$lib/types';
import { stubLayers } from '../examinations/layers.fixture';
import Illnesses from './+page.svelte';

vi.mock('$app/navigation', () => ({ invalidateAll: vi.fn() }));
vi.mock('$app/state', () => ({ page: { url: new URL('https://example.test/illnesses') } }));
vi.mock('$env/dynamic/public', () => ({ env: {} }));

const illness: Illness = {
	id: 1,
	title: 'Alergia',
	status: 'monitoring',
	diagnosed_on: '2024-04-18',
	resolved_on: null,
	clinician: null,
	notes: null,
	created_at: '',
	updated_at: ''
};
const past: Illness = {
	...illness,
	id: 2,
	title: 'Niedobór',
	status: 'resolved',
	diagnosed_on: '2025-01-20',
	resolved_on: '2025-08-15'
};

const request = vi.fn();

beforeAll(stubLayers);

beforeEach(() => {
	request.mockResolvedValue(Response.json({}, { status: 201 }));
	vi.stubGlobal('fetch', request);
});

afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
	vi.resetAllMocks();
});

describe('conditions', () => {
	it('shows current ones first and folds the resolved away', () => {
		render(Illnesses, { props: { data: { illnesses: [past, illness] } as never } });
		expect(screen.getByText('Alergia').closest('details')).toBeNull();
		screen.getByText('Monitored');
		screen.getByText('since 18 Apr 2024');
		const folded = screen.getByText('Niedobór').closest('details');
		expect(folded?.open).toBe(false);
		screen.getByText('20 Jan – 15 Aug 2025');
	});

	it('saves a condition with the chosen status', async () => {
		render(Illnesses, { props: { data: { illnesses: [] } as never } });
		await fireEvent.click(screen.getAllByRole('button', { name: 'Add condition' })[0]);
		await fireEvent.input(await screen.findByLabelText('Title'), {
			target: { value: ' Migrena ' }
		});
		expect(screen.queryByLabelText('Resolved on')).toBeNull();
		await fireEvent.click(screen.getByRole('radio', { name: 'Resolved' }));
		await fireEvent.input(await screen.findByLabelText('Resolved on'), {
			target: { value: '2026-02-01' }
		});
		await fireEvent.click(screen.getByRole('button', { name: 'Save condition' }));
		await waitFor(() => expect(request).toHaveBeenCalledTimes(1));
		const [path, init] = request.mock.calls[0];
		expect(path).toBe('/api/illnesses');
		expect(JSON.parse(init.body)).toEqual({
			title: 'Migrena',
			status: 'resolved',
			diagnosed_on: null,
			resolved_on: '2026-02-01',
			clinician: null,
			notes: null
		});
	});
});
