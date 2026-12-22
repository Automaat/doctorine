import { getLocalTimeZone, today } from '@internationalized/date';
import { api } from '$lib/apiClient';
import { monthRange, scaleMetrics, series, type Sample } from './history';
import type { PageLoad } from './$types';

export const ssr = false;

export const load: PageLoad = async ({ fetch, url, depends }) => {
	depends('app:measurements');
	const range = monthRange(url.searchParams.get('month'), today(getLocalTimeZone()));
	const metric = url.searchParams.get('metric');
	const selected = series.find(([key]) => key === metric) ?? series[0];
	const scale = selected[0] === 'weight';
	const rows = await api
		.get<Sample[]>(scale ? '/api/measurements' : '/api/measurements/daily', {
			fetch,
			query: { from: range.from, to: range.to, metrics: scale ? scaleMetrics : selected[0] }
		})
		.catch(() => null);
	return { range, selected, rows };
};
