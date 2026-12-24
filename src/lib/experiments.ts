import { formatNumber, missing } from './format';
import { tr } from './i18n';
import { serverText } from './serverText';

export type Habit =
	| 'walk'
	| 'screens'
	| 'reading'
	| 'daylight'
	| 'wind_down'
	| 'ventilation'
	| 'co2'
	| 'cycle'
	| 'stretch'
	| 'yogurt'
	| 'caffeine'
	| 'alcohol_free';

export type Outcome = 'energy' | 'focus' | 'mood';

export function habits(): Record<Habit, string> {
	return {
		walk: tr('10 minut spaceru po obiedzie', 'Walk for 10 minutes after lunch'),
		screens: tr('Odłóż ekrany 30 minut przed snem', 'Put screens away 30 minutes before bed'),
		reading: tr('15 minut czytania przed snem', 'Read for 15 minutes before bed'),
		daylight: tr('15 minut na dworze rano', 'Spend 15 minutes outdoors in the morning'),
		wind_down: tr(
			'Wyciszaj się co wieczór o tej samej porze',
			'Start winding down at the same time each evening'
		),
		ventilation: tr(
			'Wietrz sypialnię 10 minut przed snem',
			'Air the bedroom for 10 minutes before bed'
		),
		co2: tr(
			'Sprawdź CO₂ w sypialni przed snem i w razie potrzeby przewietrz',
			'Check bedroom CO₂ before bed and air the room if needed'
		),
		cycle: tr(
			'10 minut spokojnej jazdy na rowerze po obiedzie',
			'Take an easy 10-minute bike ride after lunch'
		),
		stretch: tr(
			'5 minut łagodnego rozciągania na siedząco',
			'Do five minutes of gentle seated stretches'
		),
		yogurt: tr(
			'Jedz zwykły jogurt przed południem',
			'Move your usual dairy yogurt snack to mid-morning'
		),
		caffeine: tr(
			'Wypij ostatnią kawę lub herbatę przed południem',
			'Finish your usual caffeinated drinks by noon'
		),
		alcohol_free: tr(
			'Wybierz do kolacji napój bez alkoholu',
			'Choose an alcohol-free drink with dinner'
		)
	};
}

export function outcomes(): Record<Outcome, string> {
	return {
		energy: tr('Energia rano', 'Morning energy'),
		focus: tr('Skupienie', 'Focus'),
		mood: tr('Nastrój', 'Mood')
	};
}

export interface Preset {
	habit: Habit;
	reason: string;
}

export interface DiaryEntry {
	score: number;
	adhered: boolean;
	confounder: string;
	secondary: number | null;
}

export interface Comparison {
	weeks: { count: number; mean: number | null }[];
	difference: number | null;
	conclusion: string;
	reason: string;
}

export interface Experiment {
	id: number;
	version: number;
	plan: {
		habit: Habit;
		outcome: Outcome;
		threshold: number;
		previous_day: boolean;
		time_zone: string;
		start_on: string;
		order: 'ABBA' | 'BAAB';
	};
	today: string;
	last_due: string;
	end_on: string;
	complete: boolean;
	stopped_on: string;
	decision: 'keep' | 'drop' | 'repeat' | '';
	entries: Record<string, DiaryEntry>;
	all: Comparison;
	unflagged: Comparison;
}

export type Decision = Exclude<Experiment['decision'], ''>;

/** The reader's three ways to end an experiment. */
export function decisions(): Record<Decision, { label: string; description: string }> {
	return {
		keep: {
			label: tr('Zostaje', 'Keep it'),
			description: tr('Ten nawyk staje się codziennością', 'This becomes a daily habit')
		},
		drop: {
			label: tr('Rezygnuję', 'Drop it'),
			description: tr('Wracam do zwykłego dnia', 'Back to the usual day')
		},
		repeat: {
			label: tr('Powtarzam', 'Repeat it'),
			description: tr('Sprawdzę to jeszcze raz', 'I will test it again')
		}
	};
}

/** Whether an experiment still runs, waits for a decision or is closed. */
export function phase(experiment: Experiment): 'running' | 'deciding' | 'decided' {
	if (experiment.decision) return 'decided';
	return experiment.stopped_on || experiment.complete ? 'deciding' : 'running';
}

/** Names the two kinds of weeks. The plan stores them as A and B. */
export function groupName(group: string): string {
	return group === 'A'
		? tr('zwykły dzień', 'usual day')
		: tr('dzień ze zmianą', 'day with the change');
}

/** The current day of the plan, from 1 to 28. */
export function dayNumber({ plan, today }: Pick<Experiment, 'plan' | 'today'>): number {
	const passed = (Date.parse(today) - Date.parse(plan.start_on)) / 86_400_000;
	return Math.min(28, Math.max(1, Math.round(passed) + 1));
}

/** The server's conclusion, or its reason for giving none, in the reader's language. */
export function verdict({ conclusion, reason }: Pick<Comparison, 'conclusion' | 'reason'>): string {
	if (conclusion) return serverText(conclusion).replace(/^B /, 'The new habit ');
	const sparse = /^Week (\d) has fewer than 5 entries\.$/.exec(reason);
	if (!sparse) return serverText(reason);
	return tr(
		`Za mało wpisów w tygodniu ${sparse[1]}. Potrzeba co najmniej 5.`,
		`Too few entries in week ${sparse[1]}. It needs at least 5.`
	);
}

/** Whether the plan was missed or something got in the way that day. */
export function flagged(entry: DiaryEntry): boolean {
	return !entry.adhered || !!entry.confounder;
}

/** The average of every rated day in one kind of week, or null without any. */
export function groupMean(
	{ weeks }: Pick<Comparison, 'weeks'>,
	order: string,
	group: string
): number | null {
	const mine = weeks.filter(({ count }, i) => order[i] === group && count > 0);
	const days = mine.reduce((total, { count }) => total + count, 0);
	if (!days) return null;
	return mine.reduce((total, { count, mean }) => total + count * (mean ?? 0), 0) / days;
}

export function dayOfPlan(start: string, offset: number) {
	const day = new Date(start + 'T00:00:00Z');
	day.setUTCDate(day.getUTCDate() + offset);
	return day.toISOString().slice(0, 10);
}

export function experimentDays(plan: Experiment['plan']) {
	return Array.from({ length: 28 }, (_, i) => ({
		date: dayOfPlan(plan.start_on, i),
		group: plan.order[Math.floor(i / 7)]
	}));
}

export function formatScore(score: number | null) {
	return score === null ? missing : formatNumber(score, { minimumFractionDigits: 2 });
}
