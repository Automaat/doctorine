import { formatMinutes } from '$lib/format';
import { tr } from '$lib/i18n';

export interface MusicTotal {
	family: 'music';
	day: string;
	offset_minutes: number;
	revision: number;
	coverage: 'partial' | 'complete';
	values: { listening_seconds?: number; plays?: number; skips?: number };
}

export type MusicRow =
	MusicTotal | (Pick<MusicTotal, 'family' | 'day' | 'revision'> & { withdrawn: true });

export function before(day: string, days: number) {
	const date = new Date(day + 'T00:00:00Z');
	date.setUTCDate(date.getUTCDate() - days);
	return date.getUTCFullYear() < 1 ? '0001-01-01' : date.toISOString().slice(0, 10);
}

export function duration(seconds?: number) {
	return seconds === undefined ? tr('brak danych', 'no data') : formatMinutes(seconds / 60);
}

export function week(rows: MusicRow[], from: string, to: string) {
	let seconds: number | undefined;
	let measured = 0;
	let active = 0;
	let partial = 0;
	for (const row of rows) {
		if (!('values' in row) || row.day < from || row.day > to) continue;
		if (row.coverage === 'partial') partial++;
		const value = row.values.listening_seconds;
		if (value === undefined) continue;
		seconds = (seconds ?? 0) + value;
		measured++;
		if (value > 0) active++;
	}
	return { from, to, seconds, measured, active, partial };
}
