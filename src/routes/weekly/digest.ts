import { publicComparisonPeriods, type Comparison, type ComparisonReport } from '$lib/comparisons';
import { shiftDay } from '../journal/timeline/timeline';

export function digestPeriods(end: string, today: string, weeks: number) {
	const to = end < today ? end : shiftDay(today, -1);
	const days = 7 * weeks;
	const from = shiftDay(to, 1 - days);
	return {
		current: { from, to },
		previous: { from: shiftDay(from, -days), to: shiftDay(from, -1) }
	};
}

const groups = [
	['ready', 'Gotowe'],
	['insufficient', 'za mało danych']
] as const;

function comparable(a: Comparison, b: Comparison) {
	return (
		a.id === b.id &&
		a.outcome === b.outcome &&
		a.unit === b.unit &&
		a.contrast === b.contrast &&
		a.lag === b.lag &&
		a.primary_lag === b.primary_lag &&
		!a.exploratory &&
		!b.exploratory
	);
}

export async function readDigest(
	account: number,
	periods: ReturnType<typeof digestPeriods>,
	signal: AbortSignal
) {
	function summarize(report: ComparisonReport, { from, to }: typeof periods.current) {
		if (!report || report.from !== from || report.to !== to)
			throw new Error('Unexpected report period');
		const catalog = report.questions.filter((q) => q.private === false);
		const questions = catalog.filter((q) => q.readiness !== 'locked');
		const locked = !questions.length || questions.length !== catalog.length;
		return {
			coverage: questions.length ? report.coverage : undefined,
			offsets: report.offset_days,
			context: report.context_days.length,
			questions,
			locked
		};
	}

	const { from, to } = periods.current;
	const report = await publicComparisonPeriods(account, from, to, signal);
	const current = summarize(report, periods.current);
	const previous = summarize(report.previous, periods.previous);
	const rows = groups.map(([state, title]) => ({
		title,
		items: current.questions
			.filter((q) => q.readiness === state)
			.map((q) => ({
				q,
				prior: previous.questions.find((p) => comparable(q, p))
			}))
	}));
	return {
		rows,
		locked: current.locked,
		coverage: current.coverage,
		offsets: current.offsets,
		context: current.context,
		previous:
			current.coverage && previous.coverage
				? {
						coverage: previous.coverage,
						offsets: previous.offsets,
						context: previous.context
					}
				: undefined
	};
}
