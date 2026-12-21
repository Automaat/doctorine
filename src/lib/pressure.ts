import {
	getLocalTimeZone,
	now,
	parseAbsolute,
	parseDateTime,
	toCalendarDateTime
} from '@internationalized/date';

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

interface PressureSummary {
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

export function localTime(reading?: PressureReading) {
	const time = reading
		? parseAbsolute(reading.observed_at, reading.timezone)
		: now(getLocalTimeZone());
	return toCalendarDateTime(time).toString().slice(0, 19);
}

export function pressureInput(form: FormData, editing?: PressureReading) {
	const timezone = editing?.timezone ?? getLocalTimeZone();
	const time = parseDateTime(String(form.get('time')));
	// Keep the exact instant across corrections in a repeated hour.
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

export function sourceName(row: PressureSource) {
	return row.source_id === 'manual' ? 'Manual' : row.source_id + ' / ' + row.profile;
}

export function mean(row: PressureSummary) {
	return row.count ? `${row.mean_systolic} / ${row.mean_diastolic} mmHg` : '—';
}
