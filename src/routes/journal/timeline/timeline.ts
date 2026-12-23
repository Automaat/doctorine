import type { Entry } from '../journal';

export const labels = ['workday', 'weekend', 'leave', 'home', 'away', 'travel'];
export interface Period extends Entry {
	context: string;
}
export interface Clock {
	started_at: string;
	ended_at: string;
	start_offset_minutes: number | null;
	end_offset_minutes: number | null;
	start_provenance: string;
	end_provenance: string;
	kind: string;
	category?: string;
	source_id: string;
	profile: string;
	day: string;
}
interface Reading {
	source_id: string;
	profile: string;
	metric: string;
	definition: string;
	value: number;
	unit: string;
	quality: string;
	original_day: string;
	alignment: string;
}
export interface Day {
	day: string;
	labels: string[] | null;
	conflicts: string[] | null;
	after_return: number[] | null;
	clock_status: string;
	clocks: Clock[] | null;
	ratings:
		| { source: string; observed_at: string; mood?: number; energy?: number; recovery?: number }[]
		| null;
	readings: Reading[] | null;
	signals: { source: string; label: string; as_of: string }[] | null;
}
export interface Report {
	periods: Period[];
	days: Day[];
}

export function coverage(days: Day[]) {
	const metrics = (keys: string[]) =>
		days.filter((d) => d.readings?.some((r) => keys.includes(r.metric))).length;
	const scores = (key: 'mood' | 'energy' | 'recovery') =>
		days.filter((d) => d.ratings?.some((r) => r[key] !== undefined)).length;
	return [
		['Sleep', metrics(['sleep'])],
		['HRV', metrics(['hrv'])],
		['Activity', metrics(['session', 'steps', 'activity'])],
		['Mood', scores('mood')],
		['Energy', scores('energy')],
		['Recovery', scores('recovery')]
	] as const;
}

export function shiftDay(day: string, by: number) {
	const d = new Date(day + 'T00:00:00Z');
	if (!Number.isFinite(d.getTime()) || d.toISOString().slice(0, 10) !== day) return '';
	d.setUTCDate(d.getUTCDate() + by);
	return d.getUTCFullYear() > 0 && d.getUTCFullYear() <= 9999 ? d.toISOString().slice(0, 10) : '';
}

export function clockText(at: string, offset: number | null, provenance: string) {
	if (offset === null) return at + ' · unknown offset';
	const local = new Date(Date.parse(at) + offset * 60000)
		.toISOString()
		.slice(0, 19)
		.replace('T', ' ');
	const pad = (n: number) => String(n).padStart(2, '0');
	return (
		local +
		' UTC' +
		(offset < 0 ? '-' : '+') +
		pad(Math.floor(Math.abs(offset) / 60)) +
		':' +
		pad(Math.abs(offset) % 60) +
		' · ' +
		provenance
	);
}
