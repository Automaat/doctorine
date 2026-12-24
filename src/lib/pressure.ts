import {
	getLocalTimeZone,
	now,
	parseAbsolute,
	parseDateTime,
	toCalendarDateTime
} from '@internationalized/date';
import { formatDateTime, formatNumber, missing } from './format';
import { tr } from './i18n';
import { sourceName } from './metrics';

interface PressureSource {
	source_id: string;
	profile: string;
	session_id: string;
}

export interface PressureReading extends PressureSource {
	group_id: string;
	observed_at: string;
	timezone: string;
	day: string;
	systolic: number;
	diastolic: number;
	pulse: number | null;
	device_average: boolean;
	included: boolean;
}

export interface PressureSummary {
	count: number;
	days: number;
	period_days: number;
	mean_systolic: number | null;
	mean_diastolic: number | null;
}

export interface PressureHistory {
	readings: PressureReading[];
	sessions: (PressureSource & PressureSummary)[];
	summary: PressureSummary;
}

/** Gives the wall clock where the reading was taken, or now, as `YYYY-MM-DDTHH:MM:SS`. */
export function localTime(reading?: PressureReading) {
	if (reading && /^[+-]\d\d:\d\d$/.test(reading.timezone)) {
		const zone = reading.timezone;
		const minutes =
			(Number(zone.slice(1, 3)) * 60 + Number(zone.slice(4))) * (zone[0] === '-' ? -1 : 1);
		const utc = parseAbsolute(reading.observed_at, 'UTC');
		return toCalendarDateTime(utc.add({ minutes })).toString().slice(0, 19);
	}
	const time = reading
		? parseAbsolute(reading.observed_at, reading.timezone)
		: now(getLocalTimeZone());
	return toCalendarDateTime(time).toString().slice(0, 19);
}

/**
 * Turns the form into the API's body. A correction that leaves the time alone keeps the exact
 * instant, which matters in the hour a clock change repeats.
 */
export function pressureInput(form: FormData, editing?: PressureReading) {
	const timezone = editing?.timezone ?? getLocalTimeZone();
	const time = parseDateTime(String(form.get('time')));
	const observed_at =
		editing && time.toString() === localTime(editing)
			? editing.observed_at
			: time.toDate(timezone, 'reject').toISOString();
	return {
		observed_at,
		timezone,
		unit: 'mmHg',
		session_id: String(form.get('session') ?? '').trim(),
		systolic: Number(form.get('systolic')),
		diastolic: Number(form.get('diastolic')),
		pulse: form.get('pulse') ? Number(form.get('pulse')) : null
	};
}

/** Prints when a reading was taken, on the clock of the place it was taken in. */
export function readingTime(reading: PressureReading) {
	return formatDateTime(`${localTime(reading)}Z`, 'UTC');
}

export function pairText(systolic: number | null, diastolic: number | null) {
	return systolic === null || diastolic === null
		? missing
		: `${formatNumber(systolic)}/${formatNumber(diastolic)}`;
}

export function pressureSource({ source_id }: Pick<PressureSource, 'source_id'>) {
	return source_id === 'fhir-monitor'
		? tr('ciśnieniomierz', 'blood pressure monitor')
		: sourceName(source_id);
}
