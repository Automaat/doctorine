import { formatNumber } from '$lib/format';
import { tr } from '$lib/i18n';
import { markerKey } from '$lib/markers';
import type { Examination, ResultDefinition } from '$lib/types';

export type ResultDraft = {
	id: number;
	definitionID: number | null;
	testKey: string;
	name: string;
	value: string;
	unit: string;
};

export type ResultPayload = {
	definition_id: number | null;
	test_key: string;
	name: string;
	value_text: string | null;
	value_numeric: number | null;
	value_prefix: string | null;
	unit: string | null;
	reference_min: number | null;
	reference_max: number | null;
	display_order: number;
};

const suggested = 8;
const commonUnits = [
	'%',
	'g/dl',
	'fl',
	'pg',
	'tys/ul',
	'mln/ul',
	'mg/dl',
	'g/ml',
	'mmol/l',
	'pg/ml',
	'ng/ml',
	'U/l',
	'umol/l',
	'ml/min/1.73m2',
	'uIU/ml',
	'mg/l'
];

export function emptyDraft(id: number): ResultDraft {
	return { id, definitionID: null, testKey: '', name: '', value: '', unit: '' };
}

/** Markers the reader already has results for, so a new value joins their history. */
export function definitionOptions(examinations: Examination[]): ResultDefinition[] {
	const byKey = new Map<string, ResultDefinition>();
	for (const { results } of examinations) {
		for (const result of results) {
			const definition =
				result.definition ??
				(result.definition_id === null
					? null
					: {
							id: result.definition_id,
							test_key: result.test_key,
							name: result.name,
							unit: result.unit,
							reference_min: result.reference_min,
							reference_max: result.reference_max,
							category: 'laboratory',
							created_at: result.created_at,
							updated_at: result.updated_at
						});
			if (definition !== null) byKey.set(definition.test_key, definition);
		}
	}
	return [...byKey.values()].sort((left, right) =>
		left.name.localeCompare(right.name, 'pl', { sensitivity: 'base' })
	);
}

export function unitOptions(definitions: ResultDefinition[]): string[] {
	const units = new Set(commonUnits);
	for (const { unit } of definitions) if (unit) units.add(unit);
	return [...units].sort((left, right) => left.localeCompare(right, 'pl'));
}

export function findDefinition(
	definitions: ResultDefinition[],
	text: string
): ResultDefinition | null {
	const wanted = text.trim().toLowerCase();
	if (wanted === '') return null;
	return (
		definitions.find(
			({ name, test_key }) => name.toLowerCase() === wanted || test_key.toLowerCase() === wanted
		) ?? null
	);
}

export function matchingDefinitions(
	definitions: ResultDefinition[],
	text: string
): ResultDefinition[] {
	const wanted = text.trim().toLowerCase();
	if (wanted === '') return definitions.slice(0, suggested);
	return definitions
		.filter(
			({ name, test_key }) =>
				name.toLowerCase().includes(wanted) || test_key.toLowerCase().includes(wanted)
		)
		.slice(0, suggested);
}

/** Tells two markers with similar names apart by their unit and range. */
export function definitionHint({ unit, reference_min, reference_max }: ResultDefinition): string {
	const low = reference_min === null ? '' : formatNumber(reference_min);
	const high = reference_max === null ? '' : formatNumber(reference_max);
	const range = low && high ? `${low}–${high}` : low ? `≥ ${low}` : high ? `≤ ${high}` : '';
	return [range && `${tr('norma', 'range')} ${range}`, unit].filter(Boolean).join(' ');
}

export function applyDefinition(draft: ResultDraft, definition: ResultDefinition) {
	draft.definitionID = definition.id;
	draft.testKey = definition.test_key;
	draft.name = definition.name;
	draft.unit = definition.unit ?? '';
}

/** Follows typed text: a name typed in full joins its marker, any other text starts a new one. */
export function rename(draft: ResultDraft, name: string, definitions: ResultDefinition[]) {
	draft.name = name;
	const definition = findDefinition(definitions, name);
	if (definition) return applyDefinition(draft, definition);
	draft.definitionID = null;
	draft.testKey = '';
}

function parseNumericValue(raw: string): number | null {
	const cleaned = raw
		.trim()
		.replace(',', '.')
		.replace(/^[<>]=?/, '');
	if (cleaned === '') return null;
	const parsed = Number(cleaned);
	return Number.isFinite(parsed) ? parsed : null;
}

function inferredPrefix(raw: string): string | null {
	const match = raw.trim().match(/^(<=|>=|<|>)/);
	return match?.[1] ?? null;
}

/** Turns the filled rows into the request. Rows left empty stay out, half-filled ones refuse. */
export function buildResults(drafts: ResultDraft[]): ResultPayload[] {
	const results: ResultPayload[] = [];
	const keys = new Set<string>();
	for (const [index, draft] of drafts.entries()) {
		const name = draft.name.trim();
		const value = draft.value.trim();
		const filled = [draft.testKey, draft.name, draft.value, draft.unit].some(
			(field) => field.trim() !== ''
		);
		if (!filled) continue;
		if (name === '' || value === '') {
			throw new Error(
				tr('Każdy wynik potrzebuje nazwy i wartości', 'Each result needs a name and a value')
			);
		}
		const testKey = markerKey(draft.testKey || name);
		if (testKey === '') {
			throw new Error(
				tr('Nazwa wyniku musi zawierać litery lub cyfry', 'A result name needs letters or digits')
			);
		}
		if (keys.has(testKey)) {
			throw new Error(tr(`„${name}” jest na liście dwa razy`, `“${name}” is on the list twice`));
		}
		keys.add(testKey);
		results.push({
			definition_id: draft.definitionID,
			test_key: testKey,
			name,
			value_text: value,
			value_numeric: parseNumericValue(value),
			value_prefix: inferredPrefix(value),
			unit: draft.unit.trim() || null,
			reference_min: null,
			reference_max: null,
			display_order: index + 1
		});
	}
	return results;
}
