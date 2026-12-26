import { fromAbsolute, getLocalTimeZone, toCalendarDate } from '@internationalized/date';
import type { PageLoad } from './$types';

export const ssr = false;

export const load: PageLoad = () => ({
	today: toCalendarDate(fromAbsolute(Date.now(), getLocalTimeZone())).toString()
});
