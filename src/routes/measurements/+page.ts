import { getLocalTimeZone, today } from '@internationalized/date';
import { api } from '$lib/apiClient';
import {
	measurements,
	monthRange,
	recentDays,
	scaleMetrics,
	sessionMetrics,
	type Sample
} from './history';
import type { PageLoad } from './$types';

export const ssr = false;

const overviewDays = 30;

export const load: PageLoad = async ({ fetch, url, depends }) => {
	depends('app:measurements');
	const now = today(getLocalTimeZone());
	const metric = url.searchParams.get('metric');
	const selected = measurements.find(([key]) => key === metric);
	const read = (path: string, { from, to }: { from: string; to: string }, metrics: string) =>
		api.get<Sample[]>(path, { fetch, query: { from, to, metrics } }).catch(() => null);

	if (!selected) {
		const range = recentDays(now, overviewDays);
		const metrics = measurements.map(([key]) => key).join(',');
		return {
			view: 'all' as const,
			today: now.toString(),
			range,
			rows: await read('/api/measurements/daily', range, metrics)
		};
	}

	const range = monthRange(url.searchParams.get('month'), now);
	const [key] = selected;
	const metrics = key === 'weight' ? scaleMetrics : key === 'session' ? sessionMetrics : key;
	const path = key === 'weight' ? '/api/measurements' : '/api/measurements/daily';
	return {
		view: 'one' as const,
		today: now.toString(),
		range,
		selected,
		rows: await read(path, range, metrics)
	};
};
