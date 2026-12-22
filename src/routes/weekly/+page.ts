import { fromAbsolute, getLocalTimeZone, toCalendarDate } from '@internationalized/date';
import { api, ApiError } from '$lib/apiClient';
import type { Experiment } from '$lib/experiments';
import { loadNights } from '$lib/homeAssistant';
import type { TestOrder, TreatmentEvent } from '$lib/types';
import { dailyMetrics, reviewDays, type Reading, type Sync } from './review';
import type { PageLoad } from './$types';

// The review ends on a browser-local calendar day, even on first navigation.
export const ssr = false;

async function loadPlan(fetch: typeof globalThis.fetch) {
	try {
		const orders = await api.get<TestOrder[]>('/api/weekly/plan', { fetch });
		return { orders: Array.isArray(orders) ? orders : null, unverified: false };
	} catch (error) {
		return { orders: null, unverified: error instanceof ApiError && error.status === 403 };
	}
}

export const load: PageLoad = async ({ fetch, url }) => {
	const instant = Date.now();
	const now = toCalendarDate(fromAbsolute(instant, getLocalTimeZone()));
	const days = reviewDays(url.searchParams.get('end'), now);
	const range = { from: days[0], to: days[13] };
	const [daily, samples, health, nights, plan, experiments, events] = await Promise.all([
		api
			.get<Reading[]>('/api/measurements/daily', {
				fetch,
				query: { ...range, metrics: dailyMetrics }
			})
			.catch(() => null),
		api
			.get<Reading[]>('/api/measurements', { fetch, query: { ...range, metrics: 'weight,sleep' } })
			.catch(() => null),
		api.get<Sync[]>('/api/measurements/health', { fetch }).catch(() => null),
		loadNights(range.from, range.to, fetch).catch(() => null),
		loadPlan(fetch),
		api.get<Experiment[]>('/api/experiments', { fetch }).catch(() => null),
		api.get<TreatmentEvent[]>('/api/treatment-events', { fetch }).catch(() => null)
	]);
	return {
		days,
		clock: { today: now.toString(), instant },
		daily,
		samples,
		health,
		nights,
		plan,
		experiments,
		events
	};
};
