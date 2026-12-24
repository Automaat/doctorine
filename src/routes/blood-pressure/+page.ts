import { getLocalTimeZone, today } from '@internationalized/date';
import { api } from '$lib/apiClient';
import type { PressureHistory } from '$lib/pressure';
import type { PageLoad } from './$types';

/** The first period ends on the browser's local day, which the server cannot know. */
export const ssr = false;

export const load: PageLoad = async ({ fetch, url }) => {
	const end = today(getLocalTimeZone());
	const from = url.searchParams.get('from') || end.subtract({ days: 30 }).toString();
	const to = url.searchParams.get('to') || end.toString();
	return {
		today: end.toString(),
		from,
		to,
		history: await api.get<PressureHistory>('/api/blood-pressure', { fetch, query: { from, to } })
	};
};
