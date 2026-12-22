export const units = ['g', 'mg', 'µg', 'mL', 'IU'] as const;

export interface Quantity {
	amount: string;
	unit: (typeof units)[number] | '';
}
export interface Component extends Quantity {
	name: string;
	elemental: boolean;
}
export interface Dose {
	servings: string;
	times: string[] | null;
}
export interface Plan {
	anchor: string;
	purpose: string;
	product: Quantity;
	components: Component[] | null;
	a: Dose;
	b: Dose | null;
}
export interface Revision {
	correction?: boolean;
	action: 'start' | 'change' | 'pause' | 'resume' | 'stop' | 'restart';
	revision: number;
	effective_on: string;
	recorded_at: string;
	plan: Plan | null;
	result_ids: number[];
}
export interface Evidence {
	id: number;
	examination_id: number;
	exam_date: string;
	test_key: string;
	name: string;
}
export interface Day {
	date: string;
	elemental_mg: Record<string, { day: string; average: string; incomplete: boolean }>;
	levothyroxine: {
		name: string;
		date: string;
		offset: number;
		time: string;
		uncertain: boolean;
	}[];
	products: {
		supplement_id: number;
		name: string;
		revision: number;
		phase: 'A' | 'B' | 'Daily';
		dose: Dose;
		product: Quantity;
		product_cycle_average: string;
		components: (Component & { cycle_average: string })[];
	}[];
	totals: (Component & { cycle_average: string })[];
}

export function localDate(date = new Date()) {
	return [
		date.getFullYear(),
		String(date.getMonth() + 1).padStart(2, '0'),
		String(date.getDate()).padStart(2, '0')
	].join('-');
}

export function correctionMinimum(history: Revision[]) {
	const index = history.findLastIndex((v) => !v.correction);
	return index > 0 ? history[index - 1].effective_on : undefined;
}

export function quantity({ amount, unit }: Quantity) {
	if (!amount) return unit ? `Unknown (${unit})` : 'Unknown';
	return `${amount} ${unit || '(unit unknown)'}`;
}

export function componentName(c: Component) {
	return c.elemental ? `${c.name} (elemental)` : c.name;
}

export function ingredientText(components: Component[] | null) {
	return components?.map((c) => `${componentName(c)} ${quantity(c)}`).join(' · ') ?? '';
}

export function doseText(d: Dose) {
	if (d.servings && Number(d.servings) === 0) return 'Day off';
	const servings = d.servings
		? `${d.servings} serving${Number(d.servings) === 1 ? '' : 's'}`
		: 'Servings unknown';
	return d.times?.length ? `${servings} · ${d.times.join(', ')}` : servings;
}
