import { parseDate, type CalendarDate } from '@internationalized/date';
import type { Reading } from '../weekly/review';

export type Sample = Reading & { group_id?: string; activity_category?: string };

export const training = [
	['training_moving', 'moving_duration', 'min', 'Moving time'],
	['training_elapsed', 'elapsed_duration', 'min', 'Elapsed time'],
	['training_aerobic_effect', 'garmin_training_effect', 'score', 'Aerobic training effect'],
	['training_anaerobic_effect', 'garmin_training_effect', 'score', 'Anaerobic training effect']
] as const;
export const sessionMetrics = ['session', ...training.map(([metric]) => metric)].join(',');

export const composition = [
	['body_fat', 'mass_fraction', 'percent', 'Body fat'],
	['body_water', 'mass_fraction', 'percent', 'Body water'],
	['bmi', 'body_mass_index', 'kg/m2', 'BMI'],
	['skeletal_muscle_mass', 'garmin_index', 'kg', 'Skeletal muscle'],
	['bone_mass', 'garmin_index', 'kg', 'Bone mass'],
	['fat_mass', 'from_weight_and_body_fat', 'kg', 'Fat mass'],
	['fat_free_mass', 'from_weight_and_body_fat', 'kg', 'Fat-free mass']
] as const;

export const series = [
	['weight', 'body_mass', 'kg', 'Weight and composition'],
	['steps', 'daily_total', 'count', 'Steps'],
	['distance', 'daily_total', 'm', 'Distance'],
	['active_energy', 'daily_total', 'kcal', 'Active energy'],
	['session', 'training_duration', 'min', 'Training sessions'],
	['moderate_intensity', 'daily_total', 'min', 'Moderate intensity'],
	['vigorous_intensity', 'daily_total', 'min', 'Vigorous intensity'],
	['sedentary_time', 'daily_total', 'min', 'Sedentary time'],
	['resting_heart_rate', 'daily_resting', 'bpm', 'Resting heart rate'],
	['hrv', 'garmin_overnight_average', 'ms', 'HRV · Garmin overnight'],
	['stress', 'garmin_daily_average', 'score', 'Average stress'],
	['stress_max', 'garmin_daily_max', 'score', 'Maximum stress'],
	['stress_time', 'daily_total', 'min', 'Time under stress'],
	['stress_rest', 'daily_total', 'min', 'Rest time during stress monitoring'],
	['body_battery', 'garmin_at_wake', 'score', 'Body Battery at wake'],
	['body_battery_high', 'garmin_daily_max', 'score', 'Body Battery high'],
	['body_battery_low', 'garmin_daily_min', 'score', 'Body Battery low'],
	['body_battery_charged', 'daily_total', 'points', 'Body Battery charged'],
	['body_battery_drained', 'daily_total', 'points', 'Body Battery drained'],
	['sleep', 'total', 'min', 'Sleep duration'],
	['sleep_score', 'garmin_overall', 'score', 'Sleep score'],
	['sleep_awake', 'awake_duration', 'min', 'Time awake'],
	['sleep_awakenings', 'awake_count', 'count', 'Awakenings'],
	['sleep_heart_rate', 'average', 'bpm', 'Sleep heart rate'],
	['sleep_respiration', 'average', 'brpm', 'Sleep respiration'],
	['sleep_stress', 'garmin_average', 'score', 'Sleep stress']
] as const;

export const scaleMetrics = ['weight', ...composition.map(([metric]) => metric)].join(',');

export function monthError(month: string, current: string) {
	if (!/^\d{4}-(0[1-9]|1[0-2])$/.test(month) || month < '0001-01')
		return 'Enter a valid month in YYYY-MM format.';
	return month > current ? 'Choose the current month or an earlier month.' : '';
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

function matches(row: Sample, [metric, definition, unit]: readonly string[]) {
	return (
		!row.room_id && row.metric === metric && row.definition === definition && row.unit === unit
	);
}

function groupKey(row: Sample) {
	return JSON.stringify([row.source_id, row.profile, row.group_id]);
}

export function history(days: string[], selected: (typeof series)[number], rows: Sample[]) {
	// Each response is scoped to one owner and already excludes superseded revisions.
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
		// List uses Daily's priority and latest-first order within a weight series.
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

export function valueText(row: Sample) {
	const unit = row.unit === 'percent' ? '%' : row.unit === 'kg/m2' ? 'kg/m²' : row.unit;
	return row.value.toLocaleString('en-GB', { maximumSignificantDigits: 8 }) + ' ' + unit;
}

export function stamp(row: Sample) {
	if (!row.observed_at) return 'Date only';
	if (!row.timezone) return 'Time zone unavailable';
	if (
		!row.ended_at &&
		(row.definition === 'daily_total' ||
			(row.source_id === 'garmin-personal' && row.metric !== 'weight'))
	)
		return 'Daily summary · ' + row.timezone;
	try {
		const format = new Intl.DateTimeFormat('en-GB', {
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
		return 'Local time unavailable';
	}
}
