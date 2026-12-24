import { getLocalTimeZone, today as calendarToday } from '@internationalized/date';
import { api } from '$lib/apiClient';
import type { Examination, TestOrder } from '$lib/types';
import type { Consent, Entry } from './journal/journal';
import { dailyMetrics, reviewDays, type Reading, type Sync } from './weekly/review';
import type { PageLoad } from './$types';

// "Today" is the reader's local day, which only the browser knows.
export const ssr = false;

async function routineLogged(fetch: typeof globalThis.fetch, day: string) {
	const consents = await api.get<Consent[]>('/api/consents', { fetch });
	const active = consents.some(
		({ source, purpose, granted }) => source === 'doctorine' && purpose === 'journal' && granted
	);
	if (!active) return null;
	const entries = await api.get<Entry[]>('/api/journal', {
		fetch,
		query: { from: day, to: day, history: 'false' }
	});
	return entries.some((entry) => entry.provenance === 'routine' && !entry.withdrawn);
}

export const load: PageLoad = async ({ fetch }) => {
	const now = calendarToday(getLocalTimeZone());
	const days = reviewDays(null, now);
	const today = now.toString();
	const [examinations, testOrders, daily, health, logged] = await Promise.all([
		api.get<Examination[]>('/api/examinations', { fetch }),
		api.get<TestOrder[]>('/api/test-orders', { query: { status: 'requested' }, fetch }),
		api
			.get<Reading[]>('/api/measurements/daily', {
				fetch,
				query: { from: days[0], to: today, metrics: dailyMetrics }
			})
			.catch(() => null),
		api.get<Sync[]>('/api/measurements/health', { fetch }).catch(() => null),
		routineLogged(fetch, today).catch(() => null)
	]);
	return {
		examinations,
		testOrders,
		days,
		clock: { today, instant: Date.now() },
		daily,
		health,
		/** Whether today's routine entry is saved. Null when the journal is off or unavailable. */
		logged
	};
};
