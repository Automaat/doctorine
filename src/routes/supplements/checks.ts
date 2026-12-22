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

export const limits = [
	{
		name: 'Magnesium',
		mg: 350,
		scope: 'Supplements and medicines only. Medicine amounts are missing. Food is excluded.',
		url: 'https://ods.od.nih.gov/factsheets/magnesium-HealthProfessional/'
	},
	{
		name: 'Zinc',
		mg: 40,
		scope: 'Total from food and supplements. Food intake is unknown.',
		url: 'https://ods.od.nih.gov/factsheets/Zinc-HealthProfessional/'
	}
];

// The API returns exact, nonnegative decimals. A fractional excess can be
// smaller than the spacing between two JavaScript numbers at the limit.
export function compare(amount: string, limit: number) {
	if (!amount) return 'unknown';
	const [whole, fraction] = amount.split('.');
	if (Number(whole) < limit) return 'below';
	if (Number(whole) > limit || /[1-9]/.test(fraction ?? '')) return 'above';
	return 'at';
}

function minutes(clock: string) {
	const [hour, minute] = clock.split(':').map(Number);
	return hour * 60 + minute;
}

export function timing(day: Day, groups: Map<string, Contribution[]>) {
	const minerals = ['calcium', 'calcium carbonate', 'iron', 'ferrous sulfate']
		.flatMap((key) => groups.get(key) ?? [])
		.filter(scheduled);
	return minerals.flatMap((entry) => {
		const times = entry.product.dose.times ?? [];
		const matches = day.levothyroxine.flatMap((tablet) => {
			// A missing time spans every local minute of that date.
			const start = tablet.offset * 1440 + (tablet.time ? minutes(tablet.time) : 0);
			const end = tablet.time ? start : start + 1439;
			const overlaps = times.length
				? times.some((time) => minutes(time) > start - 240 && minutes(time) < end + 240)
				: start < 1439 + 240 && end > -240;
			return overlaps ? [{ entry, tablet, conflict: !!tablet.time && times.length > 0 }] : [];
		});
		// Adjacent dates can share the same missing timing information.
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
