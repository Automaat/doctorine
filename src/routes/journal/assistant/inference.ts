import { type Comparison, type ComparisonReport, outcomes, lags } from '$lib/comparisons';
import { shiftDay } from '../timeline/timeline';

const fields = ['energy', 'sleepiness', 'mood'] as const;
type Field = (typeof fields)[number];

function datedEvidence(q: Comparison, from: string, to: string) {
	const [start, end] = {
		same: [0, 0],
		next: [1, 1],
		'2-7': [2, 7],
		'8-14': [8, 14],
		'15-28': [15, 28]
	}[q.lag];
	const windows: [string, string][] = [];
	function record(anchor: string, dates: string[]) {
		const last = shiftDay(anchor, end);
		if (!last || anchor < from || last > to) return false;
		if (windows.some(([a, b]) => anchor <= shiftDay(b, 1) && a <= shiftDay(last, 1))) return false;
		windows.push([anchor, last]);
		const first = shiftDay(anchor, start);
		return (
			dates.length * 2 >= end - start + 1 &&
			dates.every(
				(date, i) =>
					date >= first &&
					date <= last &&
					shiftDay(date, 0) === date &&
					(i === 0 || dates[i - 1] < date)
			)
		);
	}
	return (
		!q.missing.length &&
		q.independent_pairs >= 4 &&
		q.pairs.length === q.independent_pairs &&
		q.observed_days >= 2 * q.independent_pairs &&
		q.observed_days <= q.eligible_days &&
		Math.min(q.exposure_days, q.reference_days) >= q.independent_pairs &&
		q.pairs.every(
			(p) =>
				record(p.exposed, p.exposure_dates) &&
				record(p.reference, p.reference_dates) &&
				p.exposure_dates.length === p.reference_dates.length &&
				p.exposure_dates.every(
					(date, i) =>
						Date.parse(date) - Date.parse(p.exposed) ===
						Date.parse(p.reference_dates[i]) - Date.parse(p.reference)
				)
		)
	);
}

function publicResult(q: Comparison, from: string, to: string): Comparison[] {
	if (
		q.private !== false ||
		q.readiness === 'locked' ||
		q.outcome === 'libido' ||
		!Object.hasOwn(outcomes(), q.outcome) ||
		!Object.hasOwn(lags(), q.lag) ||
		!Object.hasOwn(lags(), q.primary_lag) ||
		q.id.startsWith('private_') ||
		q.id === 'treatment' ||
		q.id === 'thyroid'
	)
		return [];
	if (
		q.readiness === 'ready' &&
		(!Number.isFinite(q.difference) ||
			q.uncertainty === undefined ||
			!Number.isFinite(q.uncertainty) ||
			q.uncertainty < 0 ||
			(q.unit === 'pkt' && Math.abs(q.difference ?? 0) > 4) ||
			!datedEvidence(q, from, to))
	)
		return [];
	if (q.readiness !== 'ready' && q.readiness !== 'insufficient') return [];
	return [
		{
			id: q.id,
			title: q.title,
			contrast: q.contrast,
			outcome: q.outcome,
			unit: q.unit,
			primary_lag: q.primary_lag,
			lag: q.lag,
			exploratory: q.exploratory || q.primary_lag !== q.lag,
			private: false,
			readiness: q.readiness,
			missing: q.missing,
			next: q.next,
			eligible_days: q.eligible_days,
			observed_days: q.observed_days,
			exposure_days: q.exposure_days,
			reference_days: q.reference_days,
			independent_pairs: q.independent_pairs,
			pairs: q.pairs,
			difference: q.readiness === 'ready' ? q.difference : undefined,
			uncertainty: q.readiness === 'ready' ? q.uncertainty : undefined
		}
	];
}

export function evidence(report: ComparisonReport, from: string, to: string) {
	if (report.from !== from || report.to !== to) return;
	const questions = report.questions.flatMap((q) => publicResult(q, from, to));
	if (!questions.length) return;
	const plan = fields.filter((f) => report.plan.includes(f));
	const c = report.coverage;
	const coverage = {
		energy: c.energy ?? 0,
		sleepiness: c.sleepiness ?? 0,
		mood: c.mood ?? 0,
		routine: c.routine ?? 0,
		spontaneous: c.spontaneous ?? 0,
		unknown: c.unknown ?? 0,
		tried_not_started: c.tried_not_started ?? 0,
		no_attempt: c.no_attempt ?? 0,
		no_opportunity: c.no_opportunity ?? 0,
		attempt_missing: c.attempt_missing ?? 0,
		attempted: c.attempted ?? 0
	};
	if (
		Object.values(coverage).some((n) => !Number.isInteger(n) || n < 0 || n > 90) ||
		plan.some((field) => coverage[field] > coverage.routine)
	)
		return;
	return {
		from,
		to,
		plan,
		coverage,
		questions,
		offsetDays: report.offset_days,
		contextDays: report.context_days
	};
}

export type Evidence = NonNullable<ReturnType<typeof evidence>>;

// With the sample variance held fixed, SE² falls by SE²/(n+1) for one more independent pair.
function varianceReduction(field: Field, questions: Comparison[]) {
	let best: Comparison | undefined;
	let reduction = 0;
	for (const q of questions) {
		if (
			q.readiness !== 'ready' ||
			q.exploratory ||
			q.unit !== 'pkt' ||
			q.outcome !== field ||
			q.uncertainty === undefined
		)
			continue;
		const gain = q.uncertainty ** 2 / (q.independent_pairs + 1);
		if (gain > reduction) {
			best = q;
			reduction = gain;
		}
	}
	return { best, reduction };
}

export function followUp({ plan, coverage, questions }: Evidence) {
	const choices = plan.map((field) => ({
		field,
		days: coverage[field],
		...varianceReduction(field, questions)
	}));
	choices.sort((a, b) => a.days - b.days || b.reduction - a.reduction);
	return choices.at(0);
}
