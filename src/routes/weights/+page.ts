import { getLocalTimeZone, today as calendarToday } from '@internationalized/date';
import { api } from '$lib/apiClient';
import type { WeightEntry } from '$lib/types';
import type { Reading } from '../weekly/review';
import type { PageLoad } from './$types';

// Device readings are asked for by the reader's local day.
export const ssr = false;

const spans = 6;
const spanDays = 31;

export const load: PageLoad = async ({ fetch }) => {
	const today = calendarToday(getLocalTimeZone());
	const periods = Array.from({ length: spans }, (_, i) => ({
		from: today.subtract({ days: (i + 1) * spanDays - 1 }).toString(),
		to: today.subtract({ days: i * spanDays }).toString()
	}));
	const [weights, ...readings] = await Promise.all([
		api.get<WeightEntry[]>('/api/weights', { fetch }),
		...periods.map((period) =>
			api
				.get<Reading[]>('/api/measurements/daily', {
					fetch,
					query: { ...period, metrics: 'weight' }
				})
				.catch(() => [])
		)
	]);
	return { weights, readings: readings.flat(), today: today.toString() };
};
