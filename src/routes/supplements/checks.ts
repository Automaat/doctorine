import { tr } from '$lib/i18n';
import type { Day } from '$lib/supplements';

type Product = Day['products'][number];
export type Contribution = { product: Product; ingredient: Product['components'][number] };

export function byIngredient(day: Day) {
	const groups = new Map<string, Contribution[]>();
	for (const product of day.products) {
		for (const ingredient of product.components) {
			const key = ingredient.name.toLowerCase();
			const group = groups.get(key) ?? [];
			group.push({ product, ingredient });
			groups.set(key, group);
		}
	}
	return groups;
}

export function scheduled({ product, ingredient }: Contribution) {
	return (
		ingredient.amount !== '0' && !(product.dose.servings && Number(product.dose.servings) === 0)
	);
}

/** US upper limits, which count only pure mineral amounts. `name` matches the ingredient typed. */
export const limits = [
	{
		name: 'Magnesium',
		label: () => tr('Magnez', 'Magnesium'),
		mg: 350,
		scope: () =>
			tr(
				'Dotyczy tylko suplementów i leków, bez jedzenia. Ilości z leków nie znamy.',
				'Supplements and medicines only. Medicine amounts are missing. Food is excluded.'
			),
		url: 'https://ods.od.nih.gov/factsheets/magnesium-HealthProfessional/'
	},
	{
		name: 'Zinc',
		label: () => tr('Cynk', 'Zinc'),
		mg: 40,
		scope: () =>
			tr(
				'Dotyczy jedzenia i suplementów razem. Ilości z jedzenia nie znamy.',
				'Total from food and supplements. Food intake is unknown.'
			),
		url: 'https://ods.od.nih.gov/factsheets/Zinc-HealthProfessional/'
	}
];

/**
 * Compares an exact, nonnegative decimal from the API with a limit. An excess can be smaller than
 * the spacing between two JavaScript numbers there, so the fraction is read as text.
 */
export function exceeds(amount: string, limit: number) {
	if (!amount) return false;
	const [whole, fraction] = amount.split('.');
	return Number(whole) > limit || (Number(whole) === limit && /[1-9]/.test(fraction ?? ''));
}

/** Ingredients that can bind levothyroxine, as the reader has to spell them. */
export const binding = ['calcium', 'calcium carbonate', 'iron', 'ferrous sulfate'];

function minutes(clock: string) {
	const [hour, minute] = clock.split(':').map(Number);
	return hour * 60 + minute;
}

/**
 * Pairs calcium and iron with levothyroxine tablets less than four hours away, across midnight too.
 * A missing hour spans the whole day. Neighbouring days that miss the same facts are said once.
 */
export function timing(day: Day, groups: Map<string, Contribution[]>) {
	const minerals = binding.flatMap((key) => groups.get(key) ?? []).filter(scheduled);
	return minerals.flatMap((entry) => {
		const times = entry.product.dose.times ?? [];
		const matches = day.levothyroxine.flatMap((tablet) => {
			const start = tablet.offset * 1440 + (tablet.time ? minutes(tablet.time) : 0);
			const end = tablet.time ? start : start + 1439;
			const overlaps = times.length
				? times.some((time) => minutes(time) > start - 240 && minutes(time) < end + 240)
				: start < 1439 + 240 && end > -240;
			return overlaps ? [{ entry, tablet, conflict: !!tablet.time && times.length > 0 }] : [];
		});
		const unresolved = matches.find(({ tablet, conflict }) => tablet.offset === 0 && !conflict);
		return matches.filter(
			({ tablet }) =>
				!unresolved ||
				tablet.offset === 0 ||
				tablet.name !== unresolved.tablet.name ||
				tablet.time !== unresolved.tablet.time ||
				tablet.uncertain !== unresolved.tablet.uncertain
		);
	});
}
