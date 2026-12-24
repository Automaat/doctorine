import { formatDate } from '$lib/format';
import { count, tr } from '$lib/i18n';
import {
	groupName,
	markerFlag,
	markerGroup,
	markerGroups,
	type Flag,
	type MarkerGroup
} from '$lib/markers';
import type { Examination, ExaminationResult } from '$lib/types';

/** Titles that importers and the PDF review write themselves. They say nothing about the exam. */
const generic =
	/^(wyniki?( badań)?( laboratoryjne)?|badani[ae]( laboratoryjne)?|laborator(ium|y report)|lab(oratory)? results?)$/i;
/** A lab's order number after a title, such as "nr 12345678". */
const orderNumber = /[\s,.:·–—-]*(?:nr|no|#)?\.?\s*\d{5,}$/i;
const edges = /^[\s,.:·–—-]+|[\s,.:·–—-]+$/g;
const named = 3;

/**
 * The exam's own title, or null when it only repeats the date or an order number, or says
 * "lab results". The detail page still shows the whole title.
 */
export function ownTitle({ title, exam_date }: Pick<Examination, 'title' | 'exam_date'>) {
	const dotted = exam_date.split('-').reverse().join('.');
	const words = title.replace(exam_date, '').replace(dotted, '').replace(edges, '');
	return words && !generic.test(words.replace(orderNumber, '')) ? words : null;
}

/** Names an exam anywhere outside its own list: by its title, else by its date. */
export function examName(exam: Pick<Examination, 'title' | 'exam_date'>): string {
	const date = formatDate(exam.exam_date);
	return ownTitle(exam) ?? tr(`Wyniki z ${date}`, `Results from ${date}`);
}

export function resultCount(n: number): string {
	return count(n, ['wynik', 'wyniki', 'wyników'], ['result', 'results']);
}

/** Names an exam in a picker, where the date comes first. */
export function examOption(exam: Pick<Examination, 'title' | 'exam_date' | 'results'>): string {
	return `${formatDate(exam.exam_date)} · ${ownTitle(exam) ?? resultCount(exam.results.length)}`;
}

export function flagged({ results }: Pick<Examination, 'results'>): number {
	return results.filter((result) => markerFlag(result) !== null).length;
}

export function flaggedText(n: number): string {
	return `${n} ${tr('poza normą', 'out of range')}`;
}

/** What an exam covers: its markers when there are a few, else the groups they belong to. */
export function coverage({ results }: Pick<Examination, 'results'>): string {
	if (results.length <= named) return results.map(({ name }) => name).join(', ');
	const present = new Set(results.map(({ test_key }) => markerGroup(test_key)));
	const groups = markerGroups.filter((group) => present.has(group)).map(groupName);
	const rest = groups.length - named;
	if (rest < 2) return groups.join(', ');
	return `${groups.slice(0, named).join(', ')} ${tr(`i ${count(rest, ['inny', 'inne', 'innych'], ['other', 'others'])}`, `and ${rest} more`)}`;
}

export type ExamYear = { year: string; items: Examination[] };

/** Exams newest first, under the year they were taken in. */
export function byYear(examinations: Examination[]): ExamYear[] {
	const years = new Map<string, Examination[]>();
	const newestFirst = [...examinations].sort(
		(left, right) => right.exam_date.localeCompare(left.exam_date) || right.id - left.id
	);
	for (const exam of newestFirst) {
		const year = exam.exam_date.slice(0, 4);
		years.set(year, [...(years.get(year) ?? []), exam]);
	}
	return [...years].map(([year, items]) => ({ year, items }));
}

export type FlaggedResult = { result: ExaminationResult; flag: Flag | null };

/** One exam's results: those out of range on their own, the rest by group in reading order. */
export function readingOrder({ results }: Pick<Examination, 'results'>): {
	outside: FlaggedResult[];
	groups: { group: MarkerGroup; items: FlaggedResult[] }[];
} {
	const all = [...results]
		.sort((left, right) => left.display_order - right.display_order || left.id - right.id)
		.map((result) => ({ result, flag: markerFlag(result) }));
	const inside = all.filter(({ flag }) => flag === null);
	return {
		outside: all.filter(({ flag }) => flag !== null),
		groups: markerGroups
			.map((group) => ({
				group,
				items: inside.filter(({ result }) => markerGroup(result.test_key) === group)
			}))
			.filter(({ items }) => items.length)
	};
}

export type ExamSource = {
	documentId: number | null;
	digest: string;
	page: number;
	names: string[];
};

/** The PDF pages this exam's results were read from. A removed PDF keeps only its digest. */
export function sources({ results }: Pick<Examination, 'results'>): ExamSource[] {
	const pages = new Map<string, ExamSource>();
	for (const result of results) {
		if (!result.source_page) continue;
		const documentId = result.source_document_id ?? null;
		const digest = result.source_sha256?.slice(0, 10) ?? '';
		const key = `${documentId ?? digest}:${result.source_page}`;
		const source = pages.get(key) ?? { documentId, digest, page: result.source_page, names: [] };
		source.names.push(result.name);
		pages.set(key, source);
	}
	return [...pages.values()].sort((left, right) => left.page - right.page);
}

/** Names the kinds the app writes itself. A kind a person typed stays as it is. */
export function categoryName(category: string): string | null {
	const names: Record<string, string | null> = {
		general: null,
		laboratory: tr('Badania laboratoryjne', 'Lab work')
	};
	return category in names ? names[category] : category;
}

/** The reader's own rating of the whole exam, or null when there is none. */
export function statusName(status: Examination['result_status']): string | null {
	const names: Record<Examination['result_status'], string | null> = {
		unknown: null,
		normal: tr('W normie', 'Normal'),
		attention: tr('Do omówienia', 'Needs attention'),
		urgent: tr('Pilne', 'Urgent')
	};
	return names[status];
}
