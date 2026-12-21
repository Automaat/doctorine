import type { Examination, ExaminationResult, WeightEntry } from '$lib/types';

export type ResultRow = {
	examination: Examination;
	result: ExaminationResult;
	flag: string | null;
};

export type TrendPoint = {
	date: string;
	value: number;
	unit: string | null;
	flag: string | null;
	referenceMin: number | null;
	referenceMax: number | null;
	href: string;
};

export type TrendCard = {
	key: string;
	label: string;
	points: TrendPoint[];
};

export type ChartBounds = {
	min: number;
	max: number;
};

export type YearlyBucket = { year: string; total: number; flagged: number };

export type FlaggedTest = {
	key: string;
	name: string;
	count: number;
	high: number;
	low: number;
	unit: string | null;
};

export const chartWidth = 360;
export const chartHeight = 150;
export const chartPaddingX = 24;
export const chartPaddingTop = 18;
export const chartPaddingBottom = 28;

export const trackedTests = [
	{ key: 'tsh', label: 'TSH' },
	{ key: 'glukoza', label: 'Glucose' },
	{ key: 'witamina_d_25_oh', label: 'Vitamin D' },
	{ key: 'ast', label: 'AST' },
	{ key: 'kreatynina', label: 'Creatinine' },
	{ key: 'hemoglobina', label: 'Hemoglobin' }
];

// resultFlag derives an out-of-range flag (H/L) from a result, honouring an
// explicit flag, numeric reference bounds, and prefix-qualified values.
export function resultFlag(result: ExaminationResult): string | null {
	if (result.source_page) return result.flag;
	if (result.flag) return result.flag;
	if (result.value_numeric === null) return null;
	if (result.reference_min !== null && result.value_numeric < result.reference_min) return 'L';
	if (result.reference_max !== null && result.value_numeric > result.reference_max) return 'H';
	if (
		(result.value_prefix === '<' || result.value_prefix === '<=') &&
		result.reference_min !== null &&
		result.value_numeric <= result.reference_min
	) {
		return 'L';
	}
	if (
		(result.value_prefix === '>' || result.value_prefix === '>=') &&
		result.reference_max !== null &&
		result.value_numeric >= result.reference_max
	) {
		return 'H';
	}
	return null;
}

export function isoDate(date: Date): string {
	return date.toISOString().slice(0, 10);
}

export function lastYearCutoff(now: Date): string {
	const cutoff = new Date(now);
	cutoff.setUTCFullYear(cutoff.getUTCFullYear() - 1);
	return isoDate(cutoff);
}

// buildResultRows flattens examinations into per-result rows with derived flags,
// newest examinations first.
export function buildResultRows(examinations: Examination[]): ResultRow[] {
	return examinations.flatMap((examination) =>
		examination.results.map((result) => ({
			examination,
			result,
			flag: resultFlag(result)
		}))
	);
}

export function trendPoints(rows: ResultRow[], key: string): TrendPoint[] {
	return rows
		.filter((row) => row.result.test_key === key && row.result.value_numeric !== null)
		.map((row) => ({
			date: row.examination.exam_date,
			value: row.result.value_numeric ?? 0,
			unit: row.result.unit,
			flag: row.flag,
			referenceMin: row.result.reference_min,
			referenceMax: row.result.reference_max,
			href: `/examinations/${row.examination.id}`
		}))
		.sort((left, right) => left.date.localeCompare(right.date));
}

// weightTrendPoints converts weight entries into chronological chart points,
// reusing the lab trend rendering so the dashboard chart stays consistent.
export function weightTrendPoints(entries: WeightEntry[]): TrendPoint[] {
	return entries
		.filter((entry) => Number.isFinite(entry.weight_kg))
		.map((entry) => ({
			date: entry.measured_on,
			value: entry.weight_kg,
			unit: 'kg',
			flag: null,
			referenceMin: null,
			referenceMax: null,
			href: '/weights'
		}))
		.sort((left, right) => left.date.localeCompare(right.date));
}

export function buildYearlyBuckets(examinations: Examination[]): YearlyBucket[] {
	const buckets = new Map<string, YearlyBucket>();
	for (const examination of examinations) {
		const year = examination.exam_date.slice(0, 4);
		const bucket = buckets.get(year) ?? { year, total: 0, flagged: 0 };
		bucket.total += 1;
		if (
			examination.result_status === 'attention' ||
			examination.result_status === 'urgent' ||
			examination.results.some((result) => resultFlag(result) !== null)
		) {
			bucket.flagged += 1;
		}
		buckets.set(year, bucket);
	}
	return [...buckets.values()].sort((left, right) => left.year.localeCompare(right.year));
}

export function buildFlaggedByTest(sourceRows: ResultRow[]): FlaggedTest[] {
	const buckets = new Map<string, FlaggedTest>();
	for (const row of sourceRows) {
		const current = buckets.get(row.result.test_key) ?? {
			key: row.result.test_key,
			name: row.result.name,
			count: 0,
			high: 0,
			low: 0,
			unit: row.result.unit
		};
		current.count += 1;
		if (row.flag === 'H') current.high += 1;
		if (row.flag === 'L') current.low += 1;
		buckets.set(row.result.test_key, current);
	}
	return [...buckets.values()]
		.sort((left, right) => right.count - left.count || left.name.localeCompare(right.name))
		.slice(0, 8);
}

export function trendBounds(points: TrendPoint[]): ChartBounds {
	const values = points.flatMap((point) =>
		[point.value, point.referenceMin, point.referenceMax].filter((value) => value !== null)
	) as number[];
	if (values.length === 0) return { min: 0, max: 1 };
	let min = Math.min(...values);
	let max = Math.max(...values);
	if (min === max) {
		min -= 1;
		max += 1;
	}
	const padding = (max - min) * 0.08;
	return { min: min - padding, max: max + padding };
}

export function xFor(index: number, count: number): number {
	if (count <= 1) return chartWidth / 2;
	const plotWidth = chartWidth - chartPaddingX * 2;
	return chartPaddingX + (index / (count - 1)) * plotWidth;
}

export function yFor(value: number, bounds: ChartBounds): number {
	const plotHeight = chartHeight - chartPaddingTop - chartPaddingBottom;
	const ratio = (value - bounds.min) / (bounds.max - bounds.min);
	return chartPaddingTop + (1 - ratio) * plotHeight;
}

export function linePath(points: TrendPoint[]): string {
	if (points.length === 0) return '';
	const bounds = trendBounds(points);
	return points
		.map(
			(point, index) =>
				`${index === 0 ? 'M' : 'L'} ${xFor(index, points.length)} ${yFor(point.value, bounds)}`
		)
		.join(' ');
}

export function referenceLine(points: TrendPoint[], value: number | null): string | null {
	if (value === null) return null;
	const bounds = trendBounds(points);
	const y = yFor(value, bounds);
	return `${chartPaddingX},${y} ${chartWidth - chartPaddingX},${y}`;
}

export function latestPoint(points: TrendPoint[]): TrendPoint | null {
	return points[points.length - 1] ?? null;
}

export function previousPoint(points: TrendPoint[]): TrendPoint | null {
	return points[points.length - 2] ?? null;
}
