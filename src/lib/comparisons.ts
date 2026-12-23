import { api } from './apiClient';

export const lags = {
	same: 'Ten sam dzień',
	next: 'Następny dzień',
	'2-7': 'Dni 2–7',
	'8-14': 'Dni 8–14',
	'15-28': 'Dni 15–28'
};
export type Lag = keyof typeof lags;
export interface ComparisonRequest {
	account_id: number;
	from: string;
	to: string;
	question: string;
	lag?: Lag;
	pattern?: 'all' | 'isolated' | 'run';
	private?: boolean;
	treatment_day?: string;
}
export interface Comparison {
	id: string;
	title: string;
	contrast: string;
	outcome: string;
	unit: string;
	primary_lag: Lag;
	lag: Lag;
	exploratory: boolean;
	private: boolean;
	readiness: 'ready' | 'insufficient' | 'locked';
	missing: string[];
	next: string;
	eligible_days: number;
	observed_days: number;
	exposure_days: number;
	reference_days: number;
	independent_pairs: number;
	pairs: {
		exposed: string;
		reference: string;
		exposure_dates: string[];
		reference_dates: string[];
	}[];
	difference?: number;
	uncertainty?: number;
}
export interface ComparisonReport {
	from: string;
	to: string;
	plan: string[];
	coverage: Record<string, number>;
	offset_days: string[];
	context_days: string[];
	questions: Comparison[];
}
export const outcomes: Record<string, string> = {
	energy: 'Energia',
	mood: 'Nastrój',
	sleepiness: 'Senność',
	energy_sd: 'Zmienność energii (odchylenie standardowe)',
	post_meal: 'Senność po posiłku',
	morning_rest: 'Poranne wypoczęcie',
	hrv: 'HRV',
	overload: 'Przeciążenie',
	pleasure: 'Przyjemność',
	libido: 'Prywatna ocena',
	focus: 'Skupienie',
	interest: 'Zainteresowanie',
	sleep: 'Czas snu'
};

export function comparisons(request: ComparisonRequest, signal?: AbortSignal) {
	return api.post<ComparisonReport>('/api/journal/comparisons', request, { signal });
}

export function publicComparisons(
	account_id: number,
	from: string,
	to: string,
	signal?: AbortSignal
) {
	return comparisons({ account_id, from, to, question: 'all' }, signal);
}

export function publicComparisonPeriods(
	account_id: number,
	from: string,
	to: string,
	signal?: AbortSignal
) {
	return api.post<ComparisonReport & { previous: ComparisonReport }>(
		'/api/journal/comparisons',
		{ account_id, from, to, question: 'all', include_previous: true },
		{ signal }
	);
}
