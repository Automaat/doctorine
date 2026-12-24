import { localeTag } from './i18n';

export const missing = '—';

type DateStyle = 'date' | 'day' | 'weekday' | 'month';

const dateStyles: Record<DateStyle, Intl.DateTimeFormatOptions> = {
	date: { day: 'numeric', month: 'short', year: 'numeric' },
	day: { day: 'numeric', month: 'short' },
	weekday: { weekday: 'short', day: 'numeric', month: 'short' },
	month: { month: 'long', year: 'numeric' }
};

/** Reads the calendar date of a `YYYY-MM-DD…` value, never shifting it by a time zone. */
function calendarDate(value: string): Date | null {
	const date = new Date(`${value.slice(0, 10)}T00:00:00Z`);
	return Number.isNaN(date.getTime()) ? null : date;
}

/**
 * Prints a calendar date in the reader's language: `date` "24 gru 2026", `day` "24 gru",
 * `weekday` "czw., 24 gru", `month` "grudzień 2026".
 */
export function formatDate(value: string | null | undefined, style: DateStyle = 'date'): string {
	if (!value?.trim()) return missing;
	const date = calendarDate(value.length === 7 ? `${value}-01` : value);
	if (!date) return value;
	return new Intl.DateTimeFormat(localeTag(), { ...dateStyles[style], timeZone: 'UTC' }).format(
		date
	);
}

/** Prints a period without repeating the year, such as "18 gru – 24 gru 2026". */
export function formatRange(from: string, to: string): string {
	if (from === to) return formatDate(to);
	const sameYear = from.slice(0, 4) === to.slice(0, 4);
	return `${formatDate(from, sameYear ? 'day' : 'date')} – ${formatDate(to)}`;
}

/** Prints an instant in the reader's time zone, or in `timeZone` when the record carries one. */
export function formatDateTime(value: string | null | undefined, timeZone?: string): string {
	if (!value) return missing;
	const date = new Date(value);
	if (Number.isNaN(date.getTime())) return value;
	const options: Intl.DateTimeFormatOptions = {
		...dateStyles.date,
		hour: '2-digit',
		minute: '2-digit'
	};
	try {
		return new Intl.DateTimeFormat(localeTag(), { ...options, timeZone }).format(date);
	} catch {
		return new Intl.DateTimeFormat(localeTag(), options).format(date);
	}
}

/** Names a date by its distance from today, such as "wczoraj" or "za 3 miesiące". */
export function relativeDay(value: string, today: string): string {
	const target = calendarDate(value);
	const from = calendarDate(today);
	if (!target || !from) return value;
	const days = Math.round((target.getTime() - from.getTime()) / 86_400_000);
	const relative = new Intl.RelativeTimeFormat(localeTag(), { numeric: 'auto' });
	if (Math.abs(days) < 45) return relative.format(days, 'day');
	if (Math.abs(days) < 540) return relative.format(Math.round(days / 30.44), 'month');
	return relative.format(Math.round(days / 365.25), 'year');
}

export function formatNumber(value: number, options: Intl.NumberFormatOptions = {}): string {
	return new Intl.NumberFormat(localeTag(), { maximumFractionDigits: 2, ...options }).format(value);
}

/** Prints a change with its sign, using a true minus. */
export function formatDelta(value: number, options: Intl.NumberFormatOptions = {}): string {
	return formatNumber(value, { signDisplay: 'exceptZero', ...options }).replace('-', '−');
}

/** Prints minutes as "7 h 32 min". */
export function formatMinutes(value: number): string {
	const total = Math.round(Math.abs(value));
	const hours = Math.floor(total / 60);
	const minutes = total % 60;
	if (!hours) return `${minutes} min`;
	return minutes ? `${hours} h ${minutes} min` : `${hours} h`;
}

export function formatBytes(value: number): string {
	if (!Number.isFinite(value) || value <= 0) return '0 B';
	const units = ['B', 'KB', 'MB', 'GB'];
	let size = value;
	let unit = 0;
	while (size >= 1024 && unit < units.length - 1) {
		size /= 1024;
		unit += 1;
	}
	const digits = unit === 0 ? 0 : 1;
	return `${formatNumber(size, { minimumFractionDigits: digits, maximumFractionDigits: digits })} ${units[unit]}`;
}
