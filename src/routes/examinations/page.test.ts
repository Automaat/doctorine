import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Examination, ExaminationResult, ResultDefinition } from '$lib/types';
import Exams from './+page.svelte';
import { stubDialogs } from '$lib/testDialogs';

const invalidateAll = vi.hoisted(() => vi.fn());
vi.mock('$app/navigation', () => ({ invalidateAll }));
vi.mock('$app/state', () => ({ page: { url: new URL('https://example.test/examinations') } }));
vi.mock('$env/dynamic/public', () => ({ env: {} }));

const definition: ResultDefinition = {
	id: 42,
	test_key: 'tsh',
	name: 'TSH',
	unit: 'uIU/ml',
	reference_min: 0.27,
	reference_max: 4.2,
	category: 'laboratory',
	created_at: '',
	updated_at: ''
};
const saved: Examination = {
	id: 7,
	title: 'Wyniki laboratoryjne 2026-08-10',
	exam_date: '2026-08-10',
	category: 'laboratory',
	facility: null,
	result_status: 'unknown',
	summary: null,
	notes: null,
	results: [
		{
			id: 1,
			examination_id: 7,
			definition_id: 42,
			definition,
			test_key: 'tsh',
			name: 'TSH',
			value_text: '4,61',
			value_numeric: 4.61,
			value_prefix: null,
			unit: 'uIU/ml',
			reference_min: 0.27,
			reference_max: 4.2,
			flag: 'H',
			display_order: 1,
			created_at: '',
			updated_at: ''
		} satisfies ExaminationResult
	],
	created_at: '',
	updated_at: ''
};

const request = vi.fn();

beforeAll(stubDialogs);

beforeEach(() => {
	request.mockResolvedValue(Response.json({}, { status: 201 }));
	vi.stubGlobal('fetch', request);
});

afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
	vi.resetAllMocks();
});

function show(examinations = [saved]) {
	render(Exams, { props: { data: { examinations } as never } });
}

async function openForm() {
	await fireEvent.click(screen.getByRole('button', { name: 'Add by hand' }));
	await screen.findByLabelText('Title');
}

const set = (label: string | RegExp, value: string) =>
	fireEvent.input(screen.getByLabelText(label), { target: { value } });

const body = () => JSON.parse(request.mock.calls[0][1].body);

describe('exams', () => {
	it('tells exams apart by date, size and values out of range', () => {
		show();
		const link = screen.getByRole('link', { name: '10 Aug 2026, 1 result, 1 out of range' });
		expect(link.getAttribute('href')).toBe('/examinations/7');
		screen.getByRole('heading', { name: '2026' });
		expect(screen.getByRole('link', { name: 'Add a PDF' }).getAttribute('href')).toBe(
			'/documents?add'
		);
	});

	it('saves an exam by hand, joins a known marker and keeps the sign of a value', async () => {
		show();
		await openForm();
		await set('Title', ' Check ');
		await set('Exam date', '2026-11-20');
		await set('Marker', 'tsh');
		await set('Value', '<5,0');
		await fireEvent.click(screen.getByRole('button', { name: 'Save exam' }));
		await waitFor(() => expect(request).toHaveBeenCalledTimes(1));
		expect(request.mock.calls[0][0]).toBe('/api/examinations');
		expect(body()).toEqual({
			title: 'Check',
			exam_date: '2026-11-20',
			category: 'general',
			facility: null,
			result_status: 'unknown',
			summary: null,
			notes: null,
			results: [
				{
					definition_id: 42,
					test_key: 'tsh',
					name: 'TSH',
					value_text: '<5,0',
					value_numeric: 5,
					value_prefix: '<',
					unit: 'uIU/ml',
					reference_min: null,
					reference_max: null,
					display_order: 1
				}
			]
		});
		await waitFor(() => expect(invalidateAll).toHaveBeenCalled());
	});

	it('suggests saved markers and picks one with the keyboard', async () => {
		show();
		await openForm();
		const marker = screen.getByLabelText('Marker') as HTMLInputElement;
		await fireEvent.focus(marker);
		await fireEvent.input(marker, { target: { value: 'ts' } });
		const list = await screen.findByRole('listbox', { hidden: true });
		within(list).getByText('range 0.27–4.2 uIU/ml');
		await fireEvent.keyDown(marker, { key: 'ArrowDown' });
		expect(marker.getAttribute('aria-activedescendant')).toBeTruthy();
		await fireEvent.keyDown(marker, { key: 'Enter' });
		expect(marker.value).toBe('TSH');
		expect((screen.getByLabelText('Unit') as HTMLSelectElement).value).toBe('uIU/ml');
	});

	it('refuses a half-filled result before anything is sent', async () => {
		show();
		await openForm();
		await set('Title', 'Check');
		await set('Exam date', '2026-11-20');
		await set('Marker', 'Ferritin');
		await fireEvent.click(screen.getByRole('button', { name: 'Save exam' }));
		await screen.findAllByText('Each result needs a name and a value');
		expect(request).not.toHaveBeenCalled();
	});

	it('deletes only after a confirmation that names the exam', async () => {
		show();
		request.mockResolvedValue(new Response(null, { status: 204 }));
		await fireEvent.click(screen.getByRole('button', { name: 'Delete the exam of 10 Aug 2026' }));
		await screen.findByText(/Results from 10 Aug 2026: its results \(1\) go too/);
		expect(request).not.toHaveBeenCalled();
		await fireEvent.click(screen.getByRole('button', { name: 'Delete exam' }));
		await waitFor(() =>
			expect(request).toHaveBeenCalledWith(
				'/api/examinations/7',
				expect.objectContaining({ method: 'DELETE' })
			)
		);
	});
});
