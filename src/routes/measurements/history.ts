import { parseDate, type CalendarDate } from '@internationalized/date';
import { formatNumber } from '$lib/format';
import { localeTag, tr } from '$lib/i18n';
import { unitName } from '$lib/metrics';
import { mean, type Reading } from '../weekly/review';

export type Sample = Reading & { group_id?: string; activity_category?: string };

/** A measurement as its metric, definition and unit. All three must match, so sources stay comparable. */
export type Measurement = readonly [metric: string, definition: string, unit: string];

export const training = [
	['training_moving', 'moving_duration', 'min'],
	['training_elapsed', 'elapsed_duration', 'min'],
	['training_aerobic_effect', 'garmin_training_effect', 'score'],
	['training_anaerobic_effect', 'garmin_training_effect', 'score']
] as const;
export const sessionMetrics = ['session', ...training.map(([metric]) => metric)].join(',');

export const composition = [
	['body_fat', 'mass_fraction', 'percent'],
	['body_water', 'mass_fraction', 'percent'],
	['bmi', 'body_mass_index', 'kg/m2'],
	['skeletal_muscle_mass', 'garmin_index', 'kg'],
	['bone_mass', 'garmin_index', 'kg'],
	['fat_mass', 'from_weight_and_body_fat', 'kg'],
	['fat_free_mass', 'from_weight_and_body_fat', 'kg']
] as const;

export const series = [
	['weight', 'body_mass', 'kg'],
	['steps', 'daily_total', 'count'],
	['distance', 'daily_total', 'm'],
	['active_energy', 'daily_total', 'kcal'],
	['session', 'training_duration', 'min'],
	['moderate_intensity', 'daily_total', 'min'],
	['vigorous_intensity', 'daily_total', 'min'],
	['sedentary_time', 'daily_total', 'min'],
	['resting_heart_rate', 'daily_resting', 'bpm'],
	['hrv', 'garmin_overnight_average', 'ms'],
	['stress', 'garmin_daily_average', 'score'],
	['stress_max', 'garmin_daily_max', 'score'],
	['stress_time', 'daily_total', 'min'],
	['stress_rest', 'daily_total', 'min'],
	['body_battery', 'garmin_at_wake', 'score'],
	['body_battery_high', 'garmin_daily_max', 'score'],
	['body_battery_low', 'garmin_daily_min', 'score'],
	['body_battery_charged', 'daily_total', 'points'],
	['body_battery_drained', 'daily_total', 'points'],
	['sleep', 'total', 'min'],
	['sleep_score', 'garmin_overall', 'score'],
	['sleep_awake', 'awake_duration', 'min'],
	['sleep_awakenings', 'awake_count', 'count'],
	['sleep_heart_rate', 'average', 'bpm'],
	['sleep_respiration', 'average', 'brpm'],
	['sleep_stress', 'garmin_average', 'score']
] as const;

export const scaleMetrics = ['weight', ...composition.map(([metric]) => metric)].join(',');

/** Every measurement with a page of its own. */
export const measurements: readonly Measurement[] = [...series, ...composition];

/** Amounts per day, which a chart draws as bars from zero. The rest are levels. */
export function isAmount([metric, definition, unit]: Measurement) {
	return definition === 'daily_total' || unit === 'min' || metric === 'sleep_awakenings';
}

/** Amounts that keep growing until midnight, so today's value is not a full day yet. */
export function isGrowing([metric, definition]: Measurement) {
	return definition === 'daily_total' || metric === 'session';
}

export function monthError(month: string, current: string) {
	if (!/^\d{4}-(0[1-9]|1[0-2])$/.test(month) || month < '0001-01')
		return tr('Podaj miesiąc jako RRRR-MM', 'Enter a valid month in YYYY-MM format');
	return month > current
		? tr('Wybierz bieżący lub wcześniejszy miesiąc', 'Choose the current month or an earlier month')
		: '';
}

export function monthRange(month: string | null, today: CalendarDate) {
	const current = today.toString().slice(0, 7);
	if (!month || monthError(month, current)) month = current;
	const first = parseDate(month + '-01');
	const length = month === current ? today.day : first.calendar.getDaysInMonth(first);
	const days = Array.from({ length }, (_, i) => first.add({ days: length - i - 1 }).toString());
	return {
		month,
		current,
		previous: month > '0001-01' ? first.subtract({ months: 1 }).toString().slice(0, 7) : null,
		next: month < current ? first.add({ months: 1 }).toString().slice(0, 7) : null,
		days,
		from: days[length - 1],
		to: days[0]
	};
}

/** The last `length` days up to today, newest first. */
export function recentDays(today: CalendarDate, length: number) {
	const days = Array.from({ length }, (_, i) => today.subtract({ days: i }).toString());
	return { days, from: days[length - 1], to: days[0] };
}

function matches(row: Sample, [metric, definition, unit]: Measurement) {
	return (
		!row.room_id && row.metric === metric && row.definition === definition && row.unit === unit
	);
}

function groupKey(row: Sample) {
	return JSON.stringify([row.source_id, row.profile, row.group_id]);
}

/**
 * Sorts one response into days with their readings. A response belongs to one owner and already
 * leaves out superseded revisions. Weigh-ins keep the server's order, latest first, after a weight
 * typed by hand.
 */
export function history(days: string[], selected: Measurement, rows: Sample[]) {
	const scale = selected[0] === 'weight';
	const sessions = selected[0] === 'session';
	const groups = new Map<string, Sample[]>();
	const byDay = new Map<string, Sample[]>();
	for (const row of rows) {
		if ((scale || sessions) && row.group_id) {
			const key = groupKey(row);
			const group = groups.get(key) ?? [];
			group.push(row);
			groups.set(key, group);
		}
		if (!matches(row, selected)) continue;
		const readings = byDay.get(row.day) ?? [];
		if (scale && row.source_id === 'manual') readings.unshift(row);
		else readings.push(row);
		byDay.set(row.day, readings);
	}
	return days.map((day) => {
		const readings = byDay.get(day) ?? [];
		return {
			day,
			entries: readings.map((row) => {
				const group = row.group_id ? groups.get(groupKey(row)) : undefined;
				if (sessions && row.source_id === 'garmin-personal' && group) {
					return { row, parts: relatedParts(row, group, training) };
				}
				return { row, parts: scale && group ? relatedParts(row, group, composition) : null };
			})
		};
	});
}

function relatedParts(
	parent: Sample,
	group: Sample[],
	fields: typeof training | typeof composition
) {
	if (!parent.observed_at || group.filter((row) => row.metric === parent.metric).length !== 1)
		return null;
	return fields.map((field) => {
		const parts = group.filter((row) => matches(row, field));
		const [part] = parts;
		return parts.length === 1 &&
			part.day === parent.day &&
			part.observed_at === parent.observed_at &&
			part.ended_at === parent.ended_at &&
			(part.metric !== 'training_moving' || part.value <= parent.value) &&
			(part.metric !== 'training_elapsed' || part.value >= parent.value) &&
			part.timezone === parent.timezone
			? part
			: null;
	});
}

export type Day = ReturnType<typeof history>[number];

function duration({ observed_at, ended_at }: Sample) {
	return Date.parse(ended_at ?? '') - Date.parse(observed_at ?? '') || 0;
}

/**
 * Picks the one value a day stands for, as Today and Weekly do: all training together, the first
 * weigh-in, the longest sleep, and the mean of anything a device reports more than once.
 */
export function dayValue({ entries }: Day): number | null {
	if (!entries.length) return null;
	const rows = entries.map(({ row }) => row);
	const [first] = rows;
	if (first.metric === 'session') return rows.reduce((sum, { value }) => sum + value, 0);
	if (first.metric === 'weight') return first.value;
	if (first.metric === 'sleep')
		return rows.reduce((best, row) => (duration(row) > duration(best) ? row : best)).value;
	return mean(rows.map(({ value }) => value)).value;
}

/** The values of a period, newest first, with the mean of its full days. */
export function summary(days: Day[], selected: Measurement, today: string) {
	const points = days.map((day) => ({ day: day.day, value: dayValue(day) }));
	const known = points.filter(
		(point): point is { day: string; value: number } => point.value !== null
	);
	const full = isGrowing(selected) ? known.filter(({ day }) => day !== today) : known;
	return { points, known, latest: known[0], average: mean(full.map(({ value }) => value)).value };
}

/** Prints the value as the source reported it, without rounding. */
export function valueText(row: Sample) {
	const value = formatNumber(row.value, { maximumSignificantDigits: 8 });
	const unit = unitName(row.unit);
	return unit ? `${value} ${unit}` : value;
}

/** Says when a reading was taken, in the time zone it was taken in. */
export function stamp(row: Sample) {
	if (!row.observed_at) return tr('Bez godziny', 'Date only');
	if (!row.timezone) return tr('Brak strefy czasowej', 'Time zone unavailable');
	if (
		!row.ended_at &&
		(row.definition === 'daily_total' ||
			(row.source_id === 'garmin-personal' && row.metric !== 'weight'))
	)
		return `${tr('Podsumowanie dnia', 'Daily summary')} · ${row.timezone}`;
	try {
		const format = new Intl.DateTimeFormat(localeTag(), {
			timeZone: row.timezone,
			day: 'numeric',
			month: 'short',
			hour: '2-digit',
			minute: '2-digit',
			second: '2-digit',
			timeZoneName: 'shortOffset'
		});
		const start = format.format(new Date(row.observed_at));
		return row.ended_at ? start + ' – ' + format.format(new Date(row.ended_at)) : start;
	} catch {
		return tr('Nieznany czas lokalny', 'Local time unavailable');
	}
}
