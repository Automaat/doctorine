import { formatMinutes, formatNumber } from '$lib/format';
import { tr } from '$lib/i18n';

export interface WorkDay {
	day: string;
	coverage?: 'partial' | 'complete';
	withdrawn?: boolean;
	values?: Record<string, number>;
}

export function workRange(day: string) {
	const start = new Date(day + 'T00:00:00Z');
	start.setUTCDate(start.getUTCDate() - 30);
	const from = start.getUTCFullYear() < 1 ? '0001-01-01' : start.toISOString().slice(0, 10);
	return { family: 'work', from, to: day };
}

export function observedStreak(days: WorkDay[], day: string) {
	const byDay = new Map(days.map((row) => [row.day, row]));
	const date = new Date(day + 'T00:00:00Z');
	let count = 0;
	while (count < 31) {
		const row = byDay.get(date.toISOString().slice(0, 10));
		const active = row?.values?.active_seconds;
		if (row?.withdrawn || active === undefined) return count || null;
		if (active < 8 * 3600) return count || (row?.coverage === 'complete' ? 0 : null);
		count++;
		date.setUTCDate(date.getUTCDate() - 1);
	}
	return count;
}

/** Prints a second of the local day. A day that gains an hour runs past 24:00. */
function clock(seconds: number) {
	return [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60]
		.map((part) => String(part).padStart(2, '0'))
		.join(':');
}

type WorkMetric = { label: string; value: string };

/** Splits a day into its headline figures and the rest, leaving out what was never measured. */
export function workMetrics(row: WorkDay): { main: WorkMetric[]; more: WorkMetric[] } {
	const time = (seconds: number) => formatMinutes(seconds / 60);
	const amount = (value: number) => formatNumber(value);
	const pick = (metrics: [string, string, (value: number) => string][]) =>
		metrics.flatMap(([field, label, print]) => {
			const value = row.values?.[field];
			return value === undefined ? [] : [{ label, value: print(value) }];
		});
	return {
		main: pick([
			['active_seconds', tr('Czas aktywny', 'Active'), time],
			['start_second', tr('Początek', 'Start'), clock],
			['finish_second', tr('Koniec', 'Finish'), clock],
			['breaks', tr('Przerwy', 'Breaks'), amount]
		]),
		more: pick([
			['longest_seconds', tr('Najdłuższa sesja', 'Longest session'), time],
			['switches', tr('Zmiany aplikacji', 'App switches'), amount],
			['coding_seconds', tr('Programowanie', 'Coding'), time],
			['evening_seconds', tr('Wieczorem', 'Evening'), time],
			['editing_seconds', tr('Obróbka zdjęć', 'Photo editing'), time],
			['hobby_seconds', tr('Hobby', 'Hobbies'), time]
		])
	};
}
