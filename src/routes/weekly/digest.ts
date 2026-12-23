import { publicComparisons, type Comparison } from '$lib/comparisons';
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
	async function read({ from, to }: typeof periods.current) {
		const report = await publicComparisons(account, from, to, signal);
		if (report.from !== from || report.to !== to) throw new Error('Unexpected report period');
		const catalog = report.questions.filter((q) => q.private === false);
		const questions = catalog.filter((q) => q.readiness !== 'locked');
		const locked = questions.length !== catalog.length;
		return {
			coverage: locked && !questions.length ? undefined : report.coverage,
			offsets: report.offset_days,
			context: report.context_days.length,
			questions,
			locked
		};
	}

	// Read the current grant last so a withdrawal also hides the earlier results.
	const previous = periods.previous.from ? await read(periods.previous) : undefined;
	signal.throwIfAborted();
	const current = await read(periods.current);
	const rows = groups.map(([state, title]) => ({
		title,
		items: current.questions
			.filter((q) => q.readiness === state)
			.map((q) => ({
				q,
				prior: previous?.questions.find((p) => comparable(q, p))
			}))
	}));
	return {
		rows,
		locked: current.locked,
		coverage: current.coverage,
		offsets: current.offsets,
		context: current.context,
		previous: current.coverage ? previous?.coverage : undefined
	};
}
