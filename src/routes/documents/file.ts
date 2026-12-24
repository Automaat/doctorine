import { tr } from '$lib/i18n';
import type { DocumentRecord, Examination } from '$lib/types';

/** The file types the server keeps. */
export const accepted = '.pdf,.jpg,.jpeg,.png,.webp';

export function isPdf({ content_type }: Pick<DocumentRecord, 'content_type'>): boolean {
	return content_type === 'application/pdf';
}

/** Names a file the way a person would, such as "Zdjęcie". */
export function fileType(contentType: string): string {
	if (contentType === 'application/pdf') return 'PDF';
	return contentType.startsWith('image/') ? tr('Zdjęcie', 'Image') : tr('Plik', 'File');
}

/** Exams whose values were read from this document, newest first. */
export function readExams(document: Pick<DocumentRecord, 'id'>, examinations: Examination[]) {
	return examinations
		.map((exam) => ({
			exam,
			read: exam.results.filter(({ source_document_id }) => source_document_id === document.id)
				.length
		}))
		.filter(({ read }) => read > 0)
		.sort((left, right) => right.exam.exam_date.localeCompare(left.exam.exam_date));
}
