import { localeTag, plural, tr } from './i18n';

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
/** The minerals the checks know. The server finds them in Polish, English and Latin names. */
export type Mineral = 'calcium' | 'iron' | 'magnesium' | 'zinc';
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
		components: (Component & { cycle_average: string; minerals: Mineral[] })[];
		/** Minerals in the product name that no listed ingredient covers. */
		minerals: Mineral[];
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

/** Prints an exact decimal from the API as it is, with the reader's decimal mark. */
export function amountText(amount: string) {
	return tr(amount.replace('.', ','), amount);
}

export function unitText(unit: Quantity['unit']) {
	return unit === 'IU' ? tr('j.m.', 'IU') : unit;
}

export function quantity({ amount, unit }: Quantity) {
	if (!amount)
		return unit
			? tr(`ilość nieznana (${unitText(unit)})`, `unknown (${unit})`)
			: tr('ilość nieznana', 'unknown');
	return `${amountText(amount)} ${unit ? unitText(unit) : tr('(bez jednostki)', '(unit unknown)')}`;
}

export function componentName(c: Component) {
	return c.elemental ? `${c.name} ${tr('(czysty pierwiastek)', '(elemental)')}` : c.name;
}

export function ingredientText(components: Component[] | null) {
	return components?.map((c) => `${componentName(c)} ${quantity(c)}`).join(', ') ?? '';
}

export function isDayOff({ servings }: Dose) {
	return servings !== '' && Number(servings) === 0;
}

export function servingsText({ servings }: Dose) {
	if (!servings) return tr('liczba porcji nieznana', 'servings unknown');
	const n = Number(servings);
	const noun = plural(n, ['porcja', 'porcje', 'porcji'], ['serving', 'servings']);
	return `${amountText(servings)} ${Number.isInteger(n) ? noun : tr('porcji', 'servings')}`;
}

/** Adds the hours, as in "o 08:00 i 18:00" or "at 08:00 and 18:00". */
function at(words: string, times: string[] | null) {
	if (!times?.length) return words;
	const list = new Intl.ListFormat(localeTag(), { type: 'conjunction' }).format(times);
	return `${words} ${tr('o', 'at')} ${list}`;
}

export function doseText(dose: Dose) {
	return isDayOff(dose) ? tr('przerwa', 'day off') : at(servingsText(dose), dose.times);
}

/** Says a whole plan in one line, such as "1 porcja dziennie o 08:00". */
export function planText({ a, b }: Plan) {
	if (!b) return at(`${servingsText(a)} ${tr('dziennie', 'a day')}`, a.times);
	return tr(
		`Na zmianę, dzień A: ${doseText(a)}, dzień B: ${doseText(b)}`,
		`Alternating, day A: ${doseText(a)}, day B: ${doseText(b)}`
	);
}

/** Names what an entry in the history did. */
export function actionName(action: Revision['action']) {
	const names: Record<Revision['action'], string> = {
		start: tr('Rozpoczęcie', 'Start'),
		change: tr('Zmiana planu', 'Schedule change'),
		pause: tr('Przerwa', 'Pause'),
		resume: tr('Wznowienie', 'Resume'),
		stop: tr('Odstawienie', 'Stop'),
		restart: tr('Ponowne rozpoczęcie', 'Restart')
	};
	return names[action];
}

/** What a reader can do next, given the latest entry. */
export function nextActions(latest?: Revision): Revision['action'][] {
	if (!latest) return ['start'];
	if (latest.action === 'pause') return ['resume', 'stop'];
	if (latest.action === 'stop') return ['restart'];
	return ['change', 'pause', 'stop'];
}

/** The entry in effect on a date. A corrected entry gives way to its correction. */
export function currentOn(history: Revision[], date: string) {
	return history.findLast((v, i) => !history[i + 1]?.correction && v.effective_on <= date);
}
