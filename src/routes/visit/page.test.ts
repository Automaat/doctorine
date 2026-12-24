import { getLocalTimeZone, today } from '@internationalized/date';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { stubLayers } from '../examinations/layers.fixture';
import Visit from './+page.svelte';

vi.mock('$app/state', () => ({ page: { url: new URL('https://example.test/visit') } }));
vi.mock('$env/dynamic/public', () => ({ env: {} }));

const result = {
	id: 1,
	examination_id: 7,
	exam_date: '2026-03-01',
	name: 'Żelazo',
	test_key: 'zelazo',
	value_numeric: 0,
	value_prefix: null,
	value_text: null,
	unit: 'µg/dl',
	reference_min: 0,
	reference_max: 12.25,
	source_hash: null
};
const records = { results: [result], events: [], orders: [], pressure: null };
const request = vi.fn();

beforeAll(stubLayers);
beforeEach(() => vi.stubGlobal('fetch', request));
afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
	vi.resetAllMocks();
});

const query = (call: number) =>
	Object.fromEntries(new URL(request.mock.calls[call][0], 'https://example.test').searchParams);
const load = () => fireEvent.click(screen.getByRole('button', { name: 'Load records' }));

describe('doctor visit', () => {
	it('asks for records only when told to, for the chosen period', async () => {
		request.mockImplementation(async () => Response.json(records));
		const end = today(getLocalTimeZone());
		render(Visit);
		expect(request).not.toHaveBeenCalled();
		await load();
		await screen.findByLabelText('Żelazo 0 µg/dl');
		expect(query(0)).toEqual({
			from: end.subtract({ days: 30 }).toString(),
			to: end.toString(),
			pressure: 'false'
		});

		await fireEvent.click(screen.getByRole('radio', { name: 'Year' }));
		expect(screen.queryByLabelText('Żelazo 0 µg/dl')).toBeNull();
		await fireEvent.click(screen.getByRole('radio', { name: 'Custom' }));
		await fireEvent.input(screen.getByLabelText('From'), { target: { value: '2026-03-01' } });
		await fireEvent.input(screen.getByLabelText('To'), { target: { value: '2026-03-31' } });
		await fireEvent.click(screen.getByLabelText('Include blood pressure'));
		await load();
		await screen.findByLabelText('Żelazo 0 µg/dl');
		expect(query(1)).toEqual({ from: '2026-03-01', to: '2026-03-31', pressure: 'true' });
	});

	it('hides the records when access is gone and never sends a question', async () => {
		request
			.mockResolvedValueOnce(Response.json(records))
			.mockResolvedValueOnce(Response.json({ detail: 'Access denied' }, { status: 403 }));
		render(Visit);
		await load();
		await fireEvent.input(await screen.findByLabelText('Question 1'), {
			target: { value: 'Private words' }
		});
		await fireEvent.click(screen.getByRole('button', { name: 'Preview PDF' }));
		await waitFor(() => expect(screen.getByRole('alert').textContent).toContain('Access denied'));
		expect(screen.queryByText(/Żelazo/)).toBeNull();
		expect(JSON.stringify(request.mock.calls)).not.toContain('Private');
	});

	it('asks for another look when the records changed since they were read', async () => {
		request
			.mockResolvedValueOnce(Response.json(records))
			.mockResolvedValueOnce(
				Response.json({ ...records, results: [{ ...result, value_numeric: 4 }] })
			);
		render(Visit);
		await load();
		await screen.findByLabelText('Żelazo 0 µg/dl');
		await fireEvent.click(screen.getByRole('button', { name: 'Preview PDF' }));
		await screen.findByLabelText('Żelazo 4 µg/dl');
		screen.getByText(/Records changed/);
		expect(screen.queryByTitle('Visit PDF preview')).toBeNull();
	});

	it('keeps the font license within reach', () => {
		render(Visit);
		const link = screen.getByText('DejaVu font license').closest('a');
		expect(link?.getAttribute('download')).toBe('DejaVu-LICENSE.txt');
		expect(link?.closest('details')?.open).toBe(false);
	});
});
