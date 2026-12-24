import { formatDelta } from '$lib/format';
import { tr } from '$lib/i18n';
import { measureText, metricName } from '$lib/metrics';
import { delayed, type Series, type Sync } from './review';

const order = [
	'sleep',
	'resting_heart_rate',
	'hrv',
	'body_battery',
	'steps',
	'weight',
	'session',
	'stress'
];

/** Sorts measurements the way the Today page lists them. */
export function inReadingOrder(series: Series[]): Series[] {
	return series.toSorted((left, right) => order.indexOf(left.metric) - order.indexOf(right.metric));
}

/** Daily sums start at zero and draw as bars. Levels draw as a line. */
export function isSum(metric: string): boolean {
	return metric === 'sleep' || metric === 'steps' || metric === 'session';
}

/** A short column heading. The full name stands in the list above the table. */
export function columnName({ metric, definition }: Pick<Series, 'metric' | 'definition'>): string {
	if (definition === 'rmssd' || definition === 'sdnn') return `HRV ${definition.toUpperCase()}`;
	const names: Record<string, string> = {
		resting_heart_rate: tr('Tętno', 'Heart rate'),
		hrv: 'HRV',
		body_battery: 'Body Battery',
		weight: tr('Masa', 'Weight'),
		stress: tr('Stres', 'Stress')
	};
	return names[metric] ?? metricName(metric, definition);
}

/** Prints a change with its sign, or null when nothing can be compared. The average has the unit. */
export function changeText({ metric, unit, change }: Pick<Series, 'metric' | 'unit' | 'change'>) {
	if (change.value === null || !change.count) return null;
	const rounded =
		metric === 'weight' ? Math.round(change.value * 10) / 10 : Math.round(change.value);
	if (!rounded) return tr('bez zmian', 'no change');
	if (unit === 'min') return (rounded > 0 ? '+' : '−') + measureText(Math.abs(rounded), unit);
	return formatDelta(rounded);
}

/** Two-letter weekday names, as printed calendars use them. */
export function weekdayLetters(day: string): string {
	const names = tr('nd pn wt śr cz pt so', 'Su Mo Tu We Th Fr Sa').split(' ');
	return names[new Date(`${day}T00:00:00Z`).getUTCDay()];
}

/** Gathers the sync state of every measurement under the connection it came from. */
export function connections(health: Sync[]) {
	const groups = new Map<string, Sync[]>();
	for (const sync of health) {
		const key = JSON.stringify([sync.source_id, sync.profile]);
		groups.set(key, [...(groups.get(key) ?? []), sync]);
	}
	return [...groups.entries()].map(([key, syncs]) => ({
		key,
		source: syncs[0].source_id,
		count: syncs.length,
		last: syncs
			.flatMap(({ last_success }) => last_success ?? [])
			.sort()
			.at(-1),
		late: syncs.filter((sync) => sync.state !== 'ok' || delayed(sync))
	}));
}

/** Says why a measurement is not up to date. */
export function syncProblem(sync: Sync): string {
	const states: Record<string, string> = {
		missing: tr('brak nowych danych', 'no new data'),
		unsupported: tr('urządzenie tego nie mierzy', 'not measured by this device'),
		denied: tr('brak dostępu', 'access denied'),
		failed: tr('błąd odczytu', 'reading failed')
	};
	return states[sync.state] ?? tr('ponad dobę temu', 'over a day ago');
}
