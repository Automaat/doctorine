import {
	fromAbsolute,
	parseDate,
	toCalendarDate,
	type CalendarDate
} from '@internationalized/date';
import type { Night } from '$lib/homeAssistant';
import { localeTag, tr } from '$lib/i18n';

export interface Reading {
	day: string;
	source_id: string;
	profile: string;
	priority: number;
	sample_id: string;
	revision: number;
	metric: string;
	definition: string;
	unit: string;
	value: number;
	quality: string;
	observed_at: string | null;
	ended_at?: string;
	timezone?: string;
	room_id?: string;
}

export interface Sync {
	source_id: string;
	profile: string;
	metric: string;
	state: string;
	last_success: string | null;
	lag_seconds: number | null;
}

const firstEnd = '0001-01-14';

export function reviewDays(end: string | null, today: CalendarDate) {
	let last = today;
	if (end && /^\d{4}-\d{2}-\d{2}$/.test(end) && end >= firstEnd && end <= today.toString()) {
		try {
			last = parseDate(end);
		} catch {
			// Ignore impossible calendar dates in bookmarks.
		}
	}
	return Array.from({ length: 14 }, (_, i) => last.subtract({ days: 13 - i }).toString());
}

/** The addresses of the weeks around the one shown. Null where there is no such week. */
export function nearbyWeeks(end: string, today: string) {
	const day = parseDate(end);
	const before = day.subtract({ days: 7 }).toString();
	const after = day.add({ days: 7 }).toString();
	return {
		previous: before >= firstEnd ? `/weekly?end=${before}` : null,
		next: end >= today ? null : after >= today ? '/weekly' : `/weekly?end=${after}`
	};
}

const metrics = [
	['Weight', 'weight', 'body_mass', 'kg'],
	['Sleep', 'sleep', 'total', 'min'],
	['Steps', 'steps', 'daily_total', 'count'],
	['Training', 'session', 'training_duration', 'min'],
	['Resting heart rate', 'resting_heart_rate', 'daily_resting', 'bpm'],
	['Stress', 'stress', 'garmin_daily_average', 'score'],
	['Body Battery at wake', 'body_battery', 'garmin_at_wake', 'score'],
	['HRV · Garmin overnight', 'hrv', 'garmin_overnight_average', 'ms'],
	['HRV · RMSSD', 'hrv', 'rmssd', 'ms'],
	['HRV · SDNN', 'hrv', 'sdnn', 'ms']
] as const;

export const dailyMetrics = [...new Set(metrics.map(([, metric]) => metric))].join(',');

export function identity(row: Reading) {
	return JSON.stringify([row.source_id, row.profile, row.sample_id]);
}

export function source(row: Pick<Reading, 'source_id' | 'profile'>) {
	return [row.source_id, row.profile].filter(Boolean).join(' / ');
}

export function delayed(sync: Sync) {
	return sync.lag_seconds !== null && sync.lag_seconds >= 86400;
}

/** The local time of a reading. The offset tells apart times repeated by a clock change. */
export function localStamp(row: Reading, offset = true) {
	if (!row.observed_at) return tr('bez godziny', 'no time');
	const options: Intl.DateTimeFormatOptions = {
		hour: '2-digit',
		minute: '2-digit',
		timeZoneName: offset ? 'shortOffset' : undefined
	};
	const at = new Date(row.observed_at);
	try {
		return at.toLocaleTimeString(localeTag(), { ...options, timeZone: row.timezone });
	} catch {
		return at.toLocaleTimeString(localeTag(), options);
	}
}

function duration(row: Reading) {
	return Date.parse(row.ended_at ?? '') - Date.parse(row.observed_at ?? '');
}

function compareSleep(a: Reading, b: Reading) {
	const rank = a.priority - b.priority || duration(b) - duration(a);
	if (rank) return rank;
	for (const key of ['source_id', 'profile', 'sample_id'] as const) {
		if (a[key] !== b[key]) return a[key] < b[key] ? -1 : 1;
	}
	return 0;
}

// Home Assistant selects the longest interval at the best priority.
// Its source identity is authoritative even for equal-length intervals.
function chooseSleep(rows: Reading[], night?: Night) {
	const matched = rows.find((row) => aligned(row, night));
	if (matched) return [matched];
	return rows.sort(compareSleep).slice(0, 1);
}

export function aligned(row: Reading | undefined, night: Night | undefined) {
	return (
		!!row &&
		!!night &&
		!night.fallback &&
		row.day === night.day &&
		row.source_id === night.sleep_source_id &&
		row.profile === night.sleep_profile &&
		row.sample_id === night.sleep_sample_id &&
		Date.parse(row.observed_at ?? '') === Date.parse(night.start) &&
		Date.parse(row.ended_at ?? '') === Date.parse(night.end)
	);
}

export function mean(values: (number | null)[]) {
	const known = values.filter((v) => v !== null);
	return {
		count: known.length,
		value: known.length ? known.reduce((a, b) => a + b, 0) / known.length : null
	};
}

function deviceDayInProgress(day: string, timezone: string, instant: number) {
	try {
		return day >= toCalendarDate(fromAbsolute(instant, timezone)).toString();
	} catch (error) {
		// Browser time zone data can lag the device. Keep the browser-day exclusion.
		if (error instanceof RangeError) return false;
		throw error;
	}
}

function incompleteActivityDays(days: string[], daily: Reading[], today: string, instant: number) {
	const activity = daily.flatMap(({ day, timezone, observed_at, metric, room_id }) =>
		!room_id && timezone && (metric === 'steps' || metric === 'session')
			? [{ day, timezone, at: Date.parse(observed_at ?? day) }]
			: []
	);
	const latest = activity.sort((a, b) => b.at - a.at)[0];
	return days.slice(7).filter((day) => {
		if (day === today) return true;
		const readings = activity.filter((row) => row.day === day);
		// Before the first sync of a day, use the most recent activity zone.
		if (!readings.length && latest) readings.push(latest);
		return readings.some((row) => deviceDayInProgress(day, row.timezone, instant));
	});
}

export function reviewSeries(
	days: string[],
	daily: Reading[],
	samples: Reading[],
	nights: Night[],
	choices: Record<string, string>,
	{ today, instant }: { today: string; instant: number }
) {
	const incomplete = incompleteActivityDays(days, daily, today, instant);
	return metrics
		.map(([label, metric, definition, unit]) => {
			const matches = (row: Reading) =>
				!row.room_id && row.metric === metric && row.definition === definition && row.unit === unit;
			const defaults = daily.filter(matches);
			const alternatives = samples.filter(matches);
			let previous: Reading | undefined;
			const points = days.map((day) => {
				let rows = defaults.filter((row) => row.day === day);
				const options = alternatives.filter((row) => row.day === day);
				if (metric === 'weight') {
					const selected = choices[day] ?? (rows[0] && identity(rows[0]));
					const chosen = options.find((row) => identity(row) === selected);
					if (options.length) rows = [chosen ?? options[0]];
				}
				if (metric === 'sleep') {
					rows = chooseSleep(
						options.length ? options : rows,
						nights.find((n) => n.day === day)
					);
				}
				const first = rows[0];
				const changed =
					!!first &&
					!!previous &&
					(previous.source_id !== first.source_id || previous.profile !== first.profile);
				if (first) previous = first;
				const values = rows.map((r) => r.value);
				const value =
					metric === 'session' && values.length
						? values.reduce((a, b) => a + b)
						: mean(values).value;
				return { day, rows, options, value, changed };
			});
			const cumulative = metric === 'steps' || metric === 'session';
			const excludedDays = cumulative ? incomplete : [];
			const included = points
				.slice(7)
				.map(({ day, value }, i) => ({ day, value, before: points[i].value }))
				.filter(({ day }) => !excludedDays.includes(day));
			const periodDays = included.length;
			const current = mean(included.map((p) => p.value));
			const prior = mean(included.map((p) => p.before));
			const change = mean(
				included.map(({ day, value, before }) => {
					return day === today || value === null || before === null ? null : value - before;
				})
			);
			return {
				label,
				metric,
				definition,
				unit,
				points,
				periodDays,
				excludedDays,
				current,
				prior,
				change
			};
		})
		.filter(
			(s) =>
				['weight', 'sleep', 'steps', 'session'].includes(s.metric) ||
				s.current.count ||
				s.prior.count
		);
}

export type Series = ReturnType<typeof reviewSeries>[number];
