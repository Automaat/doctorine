import { api } from './apiClient';
import { tr } from './i18n';
import { serverText } from './serverText';

export type Lag = 'same' | 'next' | '2-7' | '8-14' | '15-28';

export function lags(): Record<Lag, string> {
	return {
		same: tr('Ten sam dzień', 'Same day'),
		next: tr('Następny dzień', 'Next day'),
		'2-7': tr('Dni 2–7', 'Days 2–7'),
		'8-14': tr('Dni 8–14', 'Days 8–14'),
		'15-28': tr('Dni 15–28', 'Days 15–28')
	};
}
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
/** How many local days one source covers in the chosen period. */
export interface SourceDays {
	observed_playbacks?: number;
	observed_seconds?: number;
	source: string;
	complete: number;
	zero: number;
	partial: number;
	missing: number;
	excluded: number;
	offset_changes: number;
}
export interface TrendMetric {
	id: string;
	unit: string;
	window: string;
	readiness: 'ready' | 'insufficient';
	telegram?: 'off' | 'new' | 'all';
	garmin?: boolean;
	days: number;
	excluded: number;
	exposure: number;
	reference: number;
	exposure_observed: number;
	reference_observed: number;
	exposure_mean?: number;
	reference_mean?: number;
	difference?: number;
	uncertainty?: number;
	pairs: { first: string; second: string; value: number; reference: number }[];
}
export interface JournalTrend {
	metrics: TrendMetric[];
	spontaneous: number;
	bored: number;
	bored_known: number;
	sleepy: number;
	sleepy_known: number;
	unknown_dose: number;
	racing: number;
	impulsive: number;
}
export interface Comparison {
	trend?: JournalTrend;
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
	/** Present only for questions answered from a connected source. */
	source_coverage?: SourceDays;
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
export function outcomes(): Record<string, string> {
	return {
		energy: tr('Energia', 'Energy'),
		mood: tr('Nastrój', 'Mood'),
		sleepiness: tr('Senność', 'Sleepiness'),
		energy_sd: tr('Zmienność energii', 'Energy variability'),
		post_meal: tr('Senność po posiłku', 'Sleepiness after a meal'),
		morning_rest: tr('Poranne wypoczęcie', 'Morning rest'),
		hrv: 'HRV',
		overload: tr('Przeciążenie', 'Overload'),
		pleasure: tr('Przyjemność', 'Pleasure'),
		libido: tr('Prywatna ocena', 'Private rating'),
		focus: tr('Skupienie', 'Focus'),
		interest: tr('Zainteresowanie', 'Interest'),
		sleep: tr('Czas snu', 'Sleep duration')
	};
}

/** The unit of a difference. Ratings are in points, which the server writes in Polish. */
export function comparisonUnit(unit: string): string {
	return unit === 'pkt' ? tr('pkt', 'pts') : unit;
}

/** Says in plain words what a comparison still needs. Other server texts pass through unchanged. */
export function comparisonNeed(text: string): string {
	const plain: Record<string, string> = {
		'Uzupełnij wynik w porównywalnych oknach': tr(
			'Zbieraj dane dalej, brakuje dni z wynikiem o podobnej porze',
			'Keep collecting, days with an outcome at a similar time are missing'
		),
		'Potrzebne są co najmniej 7 nocy odniesienia i kolejny pomiar snu': tr(
			'Potrzeba co najmniej 7 nocy z pomiarem snu i jeszcze jednej',
			'Needs at least 7 nights with a sleep reading and one more'
		),
		'Zapisz początek i koniec okresu pochłonięcia': tr(
			'Zapisuj, od kiedy do kiedy pochłonęła Cię jakaś czynność',
			'Record when an activity absorbed you, from start to end'
		),
		'Wybierz dłuższy okres z porównywalnymi dniami': tr(
			'Wybierz dłuższy okres',
			'Choose a longer period'
		),
		'Oceń natężenie obciążenia społecznego': tr(
			'Zapisuj obciążenie społeczne i jego nasilenie',
			'Record social load and how strong it was'
		),
		'Oceń natężenie obciążenia sensorycznego': tr(
			'Zapisuj obciążenie bodźcami i jego nasilenie',
			'Record sensory load and how strong it was'
		),
		'Potrzebne są treningi ze znanym rodzajem': tr(
			'Potrzebne są treningi z podanym rodzajem',
			'Needs training with a known type'
		),
		'Zapisz początek i koniec sesji skupienia': tr(
			'Zapisuj skupienie razem z czasem trwania',
			'Record focus together with its duration'
		),
		'Oznacz pobyt w domu i potwierdzoną podróż z datą powrotu': tr(
			'Oznacz podróże z datą powrotu i dni w domu',
			'Mark trips with their return date and days at home'
		),
		'Oceń trudność rozpoczęcia i przyjemność przy tej samej próbie': tr(
			'Po zaczętej czynności oceń trudność z rozpoczęciem i przyjemność',
			'After starting an activity, rate how hard it was to start and your enjoyment'
		),
		'Zapisz posiłek i rutynową senność do 2 godzin później, potrzebny jest też pomiar kroków': tr(
			'Zapisuj posiłki i oceniaj senność do 2 godzin po nich. Potrzebne są też kroki',
			'Record meals and rate your sleepiness within 2 hours. Steps are needed as well'
		),
		'Sprawdź dostępność obserwacji w obu grupach': tr(
			'Brakuje dni w obu grupach',
			'Both groups lack days'
		),
		'Brak obserwacji w pierwszej grupie': tr(
			'Brak dni w pierwszej grupie',
			'No days in the first group'
		),
		'Brak obserwacji w grupie odniesienia': tr(
			'Brak dni w drugiej grupie',
			'No days in the second group'
		),
		'Wynik w co najmniej połowie okien każdej grupy': tr(
			'Co najmniej połowa okresów w każdej grupie musi mieć wynik',
			'At least half of the periods in each group need an outcome'
		),
		'Co najmniej 4 niezależne pary z wynikiem z podobnej pory i typu dnia': tr(
			'Potrzeba co najmniej 4 par podobnych dni z wynikiem',
			'Needs at least 4 pairs of similar days with an outcome'
		)
	};
	return plain[text] ?? serverText(text);
}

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
	signal?: AbortSignal,
	shortcut = false
) {
	return api.post<ComparisonReport & { previous: ComparisonReport }>(
		shortcut ? '/api/journal/telegram/weekly' : '/api/journal/comparisons',
		{ account_id, from, to, question: 'all', include_previous: true },
		{ signal }
	);
}
