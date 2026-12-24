import { formatDate } from '$lib/format';
import { tr } from '$lib/i18n';
import type { TestOrder } from '$lib/types';

/**
 * Ready-made plans as name, required results and months between repeats. Commas separate
 * requirements. Within a requirement, any one key suffices.
 */
export function suggestions(): [string, string, number][] {
	return [
		[
			tr('Ciśnienie krwi', 'Blood pressure'),
			'blood_pressure_systolic|cisnienie_skurczowe, blood_pressure_diastolic|cisnienie_rozkurczowe',
			36
		],
		[
			tr('Przegląd stomatologiczny', 'Dental check'),
			'dental_exam|stomatolog|przeglad_stomatologiczny',
			12
		],
		[tr('Badanie wzroku', 'Eye exam'), 'eye_exam|badanie_wzroku|okulista', 60],
		['TSH', 'tsh', 12],
		[tr('Witamina B12', 'Vitamin B12'), 'witamina_b12', 12],
		[
			tr('Morfologia krwi', 'Blood count'),
			'hemoglobina, erytrocyty, hematokryt, leukocyty, plytki_krwi',
			12
		],
		[tr('Witamina D', 'Vitamin D'), 'witamina_d_25_oh|25_oh_witamina_d|witamina_d', 12],
		[tr('Kwas foliowy', 'Folate'), 'kwas_foliowy|foliany', 24],
		[
			tr('Lipidogram', 'Lipid panel'),
			'cholesterol_calkowity, cholesterol_ldl|ldl_cholesterol, cholesterol_hdl|hdl_cholesterol, triglicerydy',
			48
		],
		[tr('Glukoza lub HbA1c', 'Glucose / HbA1c'), 'glukoza|hba1c|hemoglobina_glikowana', 36],
		[
			tr('Nerki i elektrolity', 'Kidney + electrolytes'),
			'kreatynina, egfr, sod, potas, mocznik',
			24
		],
		[
			tr('Próby wątrobowe', 'Liver enzymes'),
			'alt|alat, ast|aspat, ggtp|ggt, bilirubina_calkowita',
			12
		],
		[
			tr('Badanie ogólne moczu', 'Urinalysis'),
			'mocz_ph, mocz_ciezar_wlasciwy, mocz_bialko, mocz_glukoza, mocz_leukocyty, mocz_erytrocyty, mocz_azotyny, mocz_urobilinogen',
			24
		],
		[tr('Test HIV', 'HIV screen'), 'hiv|hiv_ag_ab|hiv_1_2', 0],
		[tr('Test HCV', 'Hepatitis C screen'), 'hcv|anty_hcv|hcv_ab|przeciwciala_hcv', 0],
		[
			tr('Markery stanu zapalnego', 'Inflammation markers'),
			'crp|crp_ilosciowo|crp_met_immunochemiczna, ob',
			0
		],
		[tr('Przeciwciała tarczycowe', 'Thyroid antibodies'), 'anty_tpo, anty_tg', 0],
		[tr('Hormony płciowe', 'Sex hormones'), 'testosteron, prolaktyna, estradiol, fsh, lh', 0],
		[tr('Badanie jelita grubego', 'Colorectal screen'), 'kolonoskopia|fit|krew_utajona_w_kale', 0]
	];
}

/** Display names by test key, taken from results already saved. */
export type TestNames = Record<string, string>;

const initials = /^(tsh|ft3|ft4|alt|ast|ggtp?|crp|ob|mcv|mchc?|rdw|egfr|hba1c|hiv|hcv|fsh|lh|psa)$/;

/** Names a test key: as saved results print it, else as readable words. */
export function testName(key: string, names: TestNames = {}): string {
	if (names[key]) return names[key];
	if (initials.test(key)) return key === 'egfr' ? 'eGFR' : key.toUpperCase();
	const words = key.replaceAll('_', ' ');
	return words.charAt(0).toUpperCase() + words.slice(1);
}

/** Turns typed words into a test key, preferring a name the reader already has results for. */
export function testKey(text: string, names: TestNames = {}): string {
	const wanted = text.trim().toLocaleLowerCase('pl');
	const known = Object.entries(names).find(([, name]) => name.toLocaleLowerCase('pl') === wanted);
	if (known) return known[0];
	return wanted
		.replaceAll('ł', 'l')
		.normalize('NFD')
		.replace(/[\u0300-\u036f]/g, '')
		.replace(/[^a-z0-9]+/g, '_')
		.replace(/^_+|_+$/g, '');
}

export function parseRequirements(value: string) {
	return value.split(',').map((group) => group.split('|').map((key) => key.trim()));
}

export function groupLabel(group: string[], names: TestNames = {}) {
	return group.map((key) => testName(key, names)).join(tr(' lub ', ' or '));
}

export function requirementLabel(groups: string[][], names: TestNames = {}) {
	return groups.map((group) => groupLabel(group, names)).join(', ');
}

export function missing(order: TestOrder, ids: number[]) {
	const keys = new Set(order.candidates.filter((c) => ids.includes(c.id)).flatMap((c) => c.keys));
	return order.requirements.filter((group) => !group.some((key) => keys.has(key)));
}

export function nowQueue(order: TestOrder) {
	if (
		order.supplement_id &&
		order.date_source === 'Deferred' &&
		order.due_on &&
		order.due_on > order.today
	)
		return false;
	return order.candidates.length > 0 || (!!order.due_on && order.due_on <= order.today);
}

export function updatePath(order: TestOrder) {
	return order.supplement_id
		? `/api/supplements/reviews/${order.id}`
		: `/api/test-orders/${order.id}`;
}

export function overdue(order: TestOrder) {
	return !!order.due_on && order.due_on < order.today;
}

export function dueLabel(order: TestOrder) {
	if (!order.due_on) return tr('Bez terminu', 'No due date');
	if (order.due_on === order.today) return tr('Termin dziś', 'Due today');
	const date = formatDate(order.due_on);
	return overdue(order)
		? tr(`Po terminie · ${date}`, `Overdue · ${date}`)
		: tr(`Do ${date}`, `Due ${date}`);
}
