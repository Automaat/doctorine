import type { TestOrder } from '$lib/types';

// Commas separate requirements. Within a requirement, any one key suffices.
export const suggestions = [
	[
		'Blood pressure',
		'blood_pressure_systolic|cisnienie_skurczowe, blood_pressure_diastolic|cisnienie_rozkurczowe',
		36
	],
	['Dental check', 'dental_exam|stomatolog|przeglad_stomatologiczny', 12],
	['Eye exam', 'eye_exam|badanie_wzroku|okulista', 60],
	['TSH', 'tsh', 12],
	['Vitamin B12', 'witamina_b12', 12],
	['Blood count', 'hemoglobina, erytrocyty, hematokryt, leukocyty, plytki_krwi', 12],
	['Vitamin D', 'witamina_d_25_oh|25_oh_witamina_d|witamina_d', 12],
	['Folate', 'kwas_foliowy|foliany', 24],
	[
		'Lipid panel',
		'cholesterol_calkowity, cholesterol_ldl|ldl_cholesterol, cholesterol_hdl|hdl_cholesterol, triglicerydy',
		48
	],
	['Glucose / HbA1c', 'glukoza|hba1c|hemoglobina_glikowana', 36],
	['Kidney + electrolytes', 'kreatynina, egfr, sod, potas, mocznik', 24],
	['Liver enzymes', 'alt|alat, ast|aspat, ggtp|ggt, bilirubina_calkowita', 12],
	[
		'Urinalysis',
		'mocz_ph, mocz_ciezar_wlasciwy, mocz_bialko, mocz_glukoza, mocz_leukocyty, mocz_erytrocyty, mocz_azotyny, mocz_urobilinogen',
		24
	],
	['HIV screen', 'hiv|hiv_ag_ab|hiv_1_2', 0],
	['Hepatitis C screen', 'hcv|anty_hcv|hcv_ab|przeciwciala_hcv', 0],
	['Inflammation markers', 'crp|crp_ilosciowo|crp_met_immunochemiczna, ob', 0],
	['Thyroid antibodies', 'anty_tpo, anty_tg', 0],
	['Sex hormones', 'testosteron, prolaktyna, estradiol, fsh, lh', 0],
	['Colorectal screen', 'kolonoskopia|fit|krew_utajona_w_kale', 0]
] as const;

export function parseRequirements(value: string) {
	return value.split(',').map((group) => group.split('|').map((key) => key.trim()));
}

export function requirementLabel(groups: string[][]) {
	return groups.map((group) => group.join(' or ')).join(', ');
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

export function dueLabel(order: TestOrder) {
	if (!order.due_on) return 'No due date';
	if (order.due_on === order.today) return 'Due today';
	return `Due ${order.due_on}${order.due_on < order.today ? ' (overdue)' : ''}`;
}
