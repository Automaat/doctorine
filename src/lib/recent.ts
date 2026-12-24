import { fromDate, getLocalTimeZone, toCalendarDate } from '@internationalized/date';
import { formatDateTime, relativeDay } from './format';
import { localeTag } from './i18n';

const localDay = (date: Date) => toCalendarDate(fromDate(date, getLocalTimeZone())).toString();

/** Prints an instant as "dziś, 08:13" or "wczoraj, 23:40", and with its full date before that. */
export function recentTime(value: string, now = new Date()): string {
	const date = new Date(value);
	if (Number.isNaN(date.getTime())) return value;
	const [day, today] = [localDay(date), localDay(now)];
	const yesterday = localDay(new Date(now.getTime() - 86_400_000));
	if (day !== today && day !== yesterday) return formatDateTime(value);
	const clock = new Intl.DateTimeFormat(localeTag(), {
		hour: '2-digit',
		minute: '2-digit'
	}).format(date);
	return `${relativeDay(day, today)}, ${clock}`;
}

/** Names a time zone in words, such as "czas środkowoeuropejski", or keeps an unknown one. */
export function zoneName(zone: string): string {
	try {
		return (
			new Intl.DateTimeFormat(localeTag(), { timeZone: zone, timeZoneName: 'longGeneric' })
				.formatToParts(new Date())
				.find(({ type }) => type === 'timeZoneName')?.value ?? zone
		);
	} catch {
		return zone;
	}
}
