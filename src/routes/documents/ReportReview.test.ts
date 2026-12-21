import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { api } from '$lib/apiClient';
import type { DocumentRecord, Examination } from '$lib/types';
import ReportReview from './ReportReview.svelte';

vi.mock('$app/navigation', () => ({ goto: vi.fn() }));
vi.mock('$lib/apiClient', () => ({ api: { get: vi.fn(), post: vi.fn() } }));

const report: DocumentRecord = {
	id: 7,
	title: 'Synthetic',
	content_type: 'application/pdf',
	size_bytes: 900,
	sha256_hex: 'a'.repeat(64),
	original_filename: 'synthetic.pdf',
	document_type: 'medical',
	issued_at: null,
	created_at: '',
	notes: null,
	illness_id: null,
	illness_title: null,
	examination_id: null,
	examination_title: null
};
function review() {
	render(ReportReview, {
		props: { report, examinations: [], documents: [report], close: vi.fn() }
	});
}
afterEach(() => {
	cleanup();
	vi.resetAllMocks();
});

describe('Report review', () => {
	it('allows another date for the same key on a cumulative report page', async () => {
		vi.mocked(api.get).mockResolvedValue({
			pages: 1,
			image: 'AA==',
			text: 'Data badania: 03.04.2026\nCRP 5,0 mg/l 0-5'
		});
		const prior = {
			exam_date: '2026-04-03',
			results: [{ source_sha256: report.sha256_hex, source_page: 1, test_key: 'crp' }]
		} as Examination;
		render(ReportReview, {
			props: { report, examinations: [prior], documents: [report], close: vi.fn() }
		});
		const box = (await screen.findByRole('checkbox')) as HTMLInputElement;
		expect(box.disabled).toBe(true);
		const date = screen.getByLabelText('Examination date');
		await fireEvent.input(date, { target: { value: '2026-06-04' } });
		expect(box.disabled).toBe(false);
		await fireEvent.click(box);
		await fireEvent.input(date, { target: { value: '2026-04-03' } });
		expect(box.checked).toBe(false);
		expect(box.disabled).toBe(true);
	});
	it.each(['', 'Check the scan'])(
		'retains date warnings during manual entry with %s',
		async (warning) => {
			vi.mocked(api.get)
				.mockResolvedValueOnce({
					pages: 2,
					image: 'AA==',
					text: 'Data badania: 03.04.2026\nCRP 5,0 mg/l 0-5'
				})
				.mockResolvedValueOnce({
					pages: 2,
					image: 'AA==',
					text: 'Data badania: 04.06.2026',
					warning
				});
			review();
			await screen.findByRole('checkbox');
			await fireEvent.click(screen.getByText('Next'));
			await screen.findByText(warning || /No numeric rows/);
			await fireEvent.click(screen.getByText('Add manual result'));
			expect(screen.getByText(/This page shows 2026-06-04/)).toBeTruthy();
		}
	);
	it('requires rechecking after corrections and submits only the selected rows', async () => {
		vi.mocked(api.get).mockResolvedValue({
			pages: 1,
			image: 'AA==',
			text: 'Data badania: 03.04.2026\nCRP 5,0 mg/l 0-5\nTSH 2,5 mIU/l 1-4'
		});
		vi.mocked(api.post).mockResolvedValue({ id: 9 });
		review();
		const boxes = await screen.findAllByRole('checkbox');
		expect(boxes).toHaveLength(2);
		expect(api.post).not.toHaveBeenCalled();
		await fireEvent.click(boxes[0]);
		await fireEvent.input(screen.getByDisplayValue('5,0'), { target: { value: '<4,2' } });
		expect((boxes[0] as HTMLInputElement).checked).toBe(false);
		await fireEvent.click(boxes[0]);
		await fireEvent.click(screen.getAllByText('Reject')[1]);
		await fireEvent.click(screen.getByRole('button', { name: 'Save verified results (1)' }));
		await waitFor(() =>
			expect(api.post).toHaveBeenCalledWith('/api/documents/7/confirm', {
				exam_date: '2026-04-03',
				sha256_hex: report.sha256_hex,
				results: [
					expect.objectContaining({
						page: 1,
						confirmed: true,
						value: '<4,2',
						reference: '0-5',
						test_key: 'crp'
					})
				]
			})
		);
	});
	it('keeps manual entry available when extraction fails and never writes on discard', async () => {
		vi.mocked(api.get).mockRejectedValue(new Error('Page unavailable'));
		review();
		await screen.findByText('Page unavailable');
		await fireEvent.click(screen.getByText('Add manual result'));
		await fireEvent.input(screen.getByLabelText('Analyte'), { target: { value: 'Płytki krwi' } });
		expect((screen.getByLabelText('History key') as HTMLInputElement).value).toBe('plytki_krwi');
		await fireEvent.click(screen.getByText('Discard review'));
		expect(api.post).not.toHaveBeenCalled();
	});
});
