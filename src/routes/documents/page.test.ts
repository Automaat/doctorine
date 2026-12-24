import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import type { DocumentRecord, Examination } from '$lib/types';
import { stubLayers } from '../examinations/layers.fixture';
import Documents from './+page.svelte';

const invalidateAll = vi.hoisted(() => vi.fn());
vi.mock('$app/navigation', () => ({ invalidateAll, goto: vi.fn() }));
vi.mock('$app/state', () => ({ page: { url: new URL('https://example.test/documents') } }));
vi.mock('$env/dynamic/public', () => ({ env: {} }));

const pdf: DocumentRecord = {
	id: 4,
	title: 'Morfologia',
	document_type: 'medical',
	issued_at: '2026-06-03',
	original_filename: 'skan.pdf',
	content_type: 'application/pdf',
	size_bytes: 2048,
	sha256_hex: 'a'.repeat(64),
	notes: null,
	illness_id: null,
	illness_title: null,
	examination_id: null,
	examination_title: null,
	created_at: '2026-06-04T08:00:00Z'
};
const photo = { ...pdf, id: 5, title: 'Wypis', content_type: 'image/jpeg', issued_at: null };
const exam = {
	id: 9,
	title: 'Laboratory report',
	exam_date: '2026-06-02',
	results: [{ source_document_id: 4 }, { source_document_id: 4 }, {}]
} as Examination;

const request = vi.fn();

beforeAll(stubLayers);

beforeEach(() => vi.stubGlobal('fetch', request));

afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
	vi.resetAllMocks();
});

function show(documents: DocumentRecord[] = [pdf, photo]) {
	return render(Documents, {
		props: { data: { documents, illnesses: [], examinations: [exam] } as never }
	});
}

async function upload(name = 'wyniki.pdf') {
	await fireEvent.click(screen.getAllByRole('button', { name: 'Add document' })[0]);
	const file = new File(['%PDF-1.6'], name, { type: 'application/pdf' });
	await fireEvent.change(await screen.findByLabelText('File'), { target: { files: [file] } });
	await fireEvent.submit(document.querySelector('form')!);
	await waitFor(() => expect(request).toHaveBeenCalled());
	return request.mock.calls[0];
}

describe('documents', () => {
	it('says what each file is, links what was read from it and offers reading for PDFs only', () => {
		show();
		screen.getByText('PDF, 2.0 KB');
		screen.getByText('Image, 2.0 KB');
		screen.getByText('dated 3 Jun 2026');
		screen.getByText('added 4 Jun 2026');
		expect(
			screen.getByRole('link', { name: '2 results from 2 Jun 2026' }).getAttribute('href')
		).toBe('/examinations/9');
		expect(screen.getAllByRole('button', { name: 'Read results' })).toHaveLength(1);
		expect(screen.getByRole('link', { name: 'Download Wypis' }).getAttribute('href')).toBe(
			'/api/documents/5/download'
		);
	});

	it('uploads with the usual type and offers to read a new PDF next', async () => {
		request.mockResolvedValue(Response.json(pdf, { status: 201 }));
		show();
		const [path, init] = await upload();
		expect(path).toBe('/api/documents');
		expect(init.method).toBe('POST');
		const sent = init.body as FormData;
		expect(sent.get('document_type')).toBe('medical');
		expect([...sent.keys()].sort()).toEqual([
			'document_type',
			'examination_id',
			'file',
			'illness_id',
			'issued_at',
			'notes',
			'title'
		]);
		await screen.findAllByText('Are these lab results?');
		expect(invalidateAll).toHaveBeenCalled();
	});

	it('keeps the form open and says why an upload was refused', async () => {
		request.mockResolvedValue(Response.json({ detail: 'Uploaded file is empty' }, { status: 422 }));
		show();
		await upload();
		await screen.findAllByText('Uploaded file is empty');
		expect(invalidateAll).not.toHaveBeenCalled();
		expect(screen.queryByText('Are these lab results?')).toBeNull();
	});

	it('deletes only after a confirmation', async () => {
		request.mockResolvedValue(new Response(null, { status: 204 }));
		show();
		await fireEvent.click(screen.getByRole('button', { name: 'Delete Morfologia' }));
		await screen.findByText(/Results read from it stay/);
		expect(request).not.toHaveBeenCalled();
		await fireEvent.click(screen.getByRole('button', { name: 'Delete document' }));
		await waitFor(() =>
			expect(request).toHaveBeenCalledWith(
				'/api/documents/4',
				expect.objectContaining({ method: 'DELETE' })
			)
		);
	});
});
