import { formatNumber, missing } from './format';
import { tr } from './i18n';
import type { Examination, ExaminationResult } from './types';

export type MarkerPoint = {
	date: string;
	examinationId: number;
	examinationTitle: string;
	result: ExaminationResult;
	flag: Flag | null;
};

/** `X` keeps a flag the lab wrote in its own way, so an unusual one is never dropped. */
export type Flag = 'H' | 'L' | 'X';

export type Marker = {
	key: string;
	name: string;
	group: MarkerGroup;
	latest: MarkerPoint;
	history: MarkerPoint[];
};

export type MarkerGroup =
	| 'blood'
	| 'thyroid'
	| 'lipids'
	| 'glucose'
	| 'liver'
	| 'kidney'
	| 'minerals'
	| 'inflammation'
	| 'hormones'
	| 'urine'
	| 'other';

/** The order groups are read in. */
export const markerGroups: MarkerGroup[] = [
	'blood',
	'thyroid',
	'lipids',
	'glucose',
	'liver',
	'kidney',
	'minerals',
	'inflammation',
	'hormones',
	'urine',
	'other'
];

const patterns: [MarkerGroup, RegExp][] = [
	['urine', /^mocz_|_mocz(u|$)|^urine/],
	['thyroid', /^(f?t[34]|tsh|anty_t|a_?tpo|atg|trab|trijodotyronina|tyroksyna)/],
	['lipids', /cholesterol|triglicer|^(ldl|hdl|nie_hdl|non_hdl|apo|lpa|lipoprotein)/],
	['glucose', /^(glukoza|glucose|hba1c|insulin|homa|hemoglobina_glikowana|peptyd_c)/],
	[
		'liver',
		/^(al[ta]t?|as[tp]a?t?|alp|ggtp?|bilirubin|fosfataza|albumin|bialko_calk)(_|$)|^bilirubin/
	],
	['kidney', /^(kreatynin|creatinin|egfr|gfr|mocznik|kwas_moczowy|cystatyna|urea)/],
	[
		'minerals',
		/^(witamin|vitamin|25_oh|kwas_foliowy|folian|ferrytyn|ferritin|zelazo|iron|tibc|uibc|transferyn|sod|potas|wapn|magnez|chlor|fosfor|cynk|miedz|selen)/
	],
	['inflammation', /^(crp|ob$|ob_|esr|prokalcytonin|fibrynogen)/],
	[
		'hormones',
		/^(testosteron|estradiol|prolaktyn|progesteron|fsh|lh$|lh_|shbg|dhea|kortyzol|acth|parathormon|pth|androst)/
	],
	[
		'blood',
		/^(leukocyt|erytrocyt|hemoglobin|hematokryt|mcv|mchc?|rdw|plytki|plt|mpv|pdw|pct|p_lcr|wbc|rbc|hgb|hct|neutrofil|limfocyt|monocyt|eozynofil|bazofil|retikulocyt|erytroblast|nrbc|niedojrzale|granulocyt|ig$|ig_)/
	]
];

/**
 * Turns a printed marker name into its key. "ł" is replaced by hand because Unicode does not
 * decompose it, and a dropped letter would split one marker's history in two.
 */
export function markerKey(name: string): string {
	return name
		.toLowerCase()
		.replaceAll('ł', 'l')
		.normalize('NFD')
		.replace(/[\u0300-\u036f]/g, '')
		.replace(/[^a-z0-9]+/g, '_')
		.replace(/^_+|_+$/g, '');
}

export function markerGroup(key: string): MarkerGroup {
	return patterns.find(([, pattern]) => pattern.test(key))?.[0] ?? 'other';
}

export function groupName(group: MarkerGroup): string {
	const names: Record<MarkerGroup, string> = {
		blood: tr('Morfologia krwi', 'Blood count'),
		thyroid: tr('Tarczyca', 'Thyroid'),
		lipids: tr('Lipidy', 'Lipids'),
		glucose: tr('Gospodarka cukrowa', 'Glucose'),
		liver: tr('Wątroba', 'Liver'),
		kidney: tr('Nerki', 'Kidneys'),
		minerals: tr('Witaminy i minerały', 'Vitamins and minerals'),
		inflammation: tr('Stan zapalny', 'Inflammation'),
		hormones: tr('Hormony', 'Hormones'),
		urine: tr('Mocz', 'Urine'),
		other: tr('Pozostałe', 'Other')
	};
	return names[group];
}

/** Honours the lab's own flag first, then the saved range, then values such as "<4" at a bound. */
function resultFlag(result: ExaminationResult): string | null {
	if (result.source_page) return result.flag;
	if (result.flag) return result.flag;
	if (result.value_numeric === null) return null;
	if (result.reference_min !== null && result.value_numeric < result.reference_min) return 'L';
	if (result.reference_max !== null && result.value_numeric > result.reference_max) return 'H';
	if (
		(result.value_prefix === '<' || result.value_prefix === '<=') &&
		result.reference_min !== null &&
		result.value_numeric <= result.reference_min
	) {
		return 'L';
	}
	if (
		(result.value_prefix === '>' || result.value_prefix === '>=') &&
		result.reference_max !== null &&
		result.value_numeric >= result.reference_max
	) {
		return 'H';
	}
	return null;
}

export function markerFlag(result: ExaminationResult): Flag | null {
	const flag = resultFlag(result)?.trim().toUpperCase();
	if (!flag) return null;
	return flag === 'H' || flag === 'L' ? flag : 'X';
}

/** Collects every saved value of each marker, newest first, from all examinations. */
export function buildMarkers(examinations: Examination[]): Marker[] {
	const history = new Map<string, MarkerPoint[]>();
	const newestFirst = [...examinations].sort(
		(left, right) => right.exam_date.localeCompare(left.exam_date) || right.id - left.id
	);
	for (const examination of newestFirst) {
		for (const result of examination.results) {
			const points = history.get(result.test_key) ?? [];
			points.push({
				date: examination.exam_date,
				examinationId: examination.id,
				examinationTitle: examination.title,
				result,
				flag: markerFlag(result)
			});
			history.set(result.test_key, points);
		}
	}
	return [...history]
		.map(([key, points]) => ({
			key,
			name: points[0].result.name,
			group: markerGroup(key),
			latest: points[0],
			history: points
		}))
		.sort((left, right) => left.name.localeCompare(right.name, 'pl'));
}

/** Markers whose newest value is out of range. Older flags a newer value has cleared stay out. */
export function outOfRange(markers: Marker[]): Marker[] {
	return markers
		.filter((marker) => marker.latest.flag !== null)
		.sort((left, right) => right.latest.date.localeCompare(left.latest.date));
}

export function flagName(flag: Flag): string {
	if (flag === 'H') return tr('Powyżej normy', 'Above range');
	if (flag === 'L') return tr('Poniżej normy', 'Below range');
	return tr('Poza normą', 'Out of range');
}

export function resultText(result: ExaminationResult): string {
	if (result.value_text) return result.value_text;
	if (result.value_numeric === null) return missing;
	return `${result.value_prefix ?? ''}${formatNumber(result.value_numeric)}`;
}

/** Prints the reference range saved with the result, or null when it carries none. */
export function rangeText(result: ExaminationResult): string | null {
	if (result.source_reference) return result.source_reference;
	const { reference_min: min, reference_max: max } = result;
	if (min === null && max === null) return null;
	if (min === null) return `≤ ${formatNumber(max ?? 0)}`;
	if (max === null) return `≥ ${formatNumber(min)}`;
	return `${formatNumber(min)}–${formatNumber(max)}`;
}

/** The difference from the previous numeric value in the same unit, when there is one. */
export function change(marker: Marker): number | null {
	const { result } = marker.latest;
	if (result.value_numeric === null) return null;
	const earlier = marker.history
		.slice(1)
		.find((point) => point.result.value_numeric !== null && point.result.unit === result.unit);
	return earlier ? result.value_numeric - (earlier.result.value_numeric ?? 0) : null;
}
