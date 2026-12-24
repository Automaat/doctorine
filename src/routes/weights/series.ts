import type { TrendPoint } from '$lib/ui/TrendChart.svelte';
import type { WeightEntry } from '$lib/types';
import type { Reading } from '../weekly/review';

/** Joins typed weights with scale readings, one value per day. A typed value wins its day. */
export function weightSeries(weights: WeightEntry[], readings: Reading[]): TrendPoint[] {
	const days = new Map<string, number>();
	for (const { definition, unit, room_id, day, value } of readings) {
		if (definition === 'body_mass' && unit === 'kg' && !room_id && !days.has(day))
			days.set(day, value);
	}
	for (const { measured_on, weight_kg } of weights) days.set(measured_on, weight_kg);
	return [...days]
		.map(([date, value]) => ({ date, value }))
		.sort((left, right) => left.date.localeCompare(right.date));
}

/** Keeps the points within the last `months` months, or all of them for null. */
export function within(points: TrendPoint[], today: string, months: number | null): TrendPoint[] {
	if (months === null) return points;
	const from = new Date(`${today}T00:00:00Z`);
	from.setUTCMonth(from.getUTCMonth() - months);
	const first = from.toISOString().slice(0, 10);
	return points.filter(({ date }) => date >= first);
}
