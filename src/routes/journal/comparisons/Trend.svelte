<script module lang="ts">
	import { comparisonUnit, type TrendMetric } from '$lib/comparisons';
	import { formatDelta, formatNumber } from '$lib/format';
	import { tr } from '$lib/i18n';
	export function trendLabels(): Record<string, string> {
		return {
			change: tr(
				'Zmiana pierwszej oceny energii do następnego dnia w tym samym sześciogodzinnym przedziale',
				'Change in first energy rating by the next day in the same six-hour band'
			),
			high: tr(
				'Wysoka energia po śnie (co najmniej punkt ponad średnią o tej porze). Średnie z ostatnich 28 dni okresu wymagają 7 nocy i 7 ocen. Przy średniej energii powyżej 4 próg przekracza skalę i wynik jest niedostępny.',
				'High energy after sleep (at least one point above average for that time). Averages need 7 nights and 7 ratings in the preceding 28 days of the period. An energy average above 4 puts the threshold beyond the scale and leaves the outcome unavailable.'
			),
			sleep: tr(
				'Sen zakończony tego dnia przed wieczornym wpisem',
				'Sleep ending that day before the evening entry'
			),
			mood_change: tr(
				'Zmienność nastroju w tym samym wpisie od 18:00',
				'Mood changes in the same entry from 18:00 onwards'
			),
			difficulty: tr(
				'Pierwszy start z obiema ocenami każdego dnia. Wynik ujemny oznacza mniejszą trudność.',
				'First start with both ratings each day. A negative difference means less difficulty.'
			),
			low_drive: tr(
				'Mała chęć działania (1–2) w ostatniej ocenie po południu lub wieczorem po pierwszej ocenie z godz. 5–12',
				'Low drive to act (1–2) at the last rating from noon onwards after the first rating from 05:00 to noon'
			),
			bored: tr(
				'Ziewanie przy znudzeniu i bez niego w tym samym wpisie',
				'Yawning with versus without boredom in the same check-in'
			),
			sleepy: tr(
				'Ziewanie przy senności 4–5 i 1–2 w tym samym wpisie',
				'Yawning at sleepiness 4–5 versus 1–2 in the same check-in'
			),
			yawned: tr(
				'Ziewanie do 4 godzin po ostatniej dawce',
				'Yawning within 4 hours after the last dose'
			),
			energy: tr(
				'Energia do 4 godzin po ostatniej dawce',
				'Energy within 4 hours after the last dose'
			),
			uneasy: tr(
				'Niepokój do 4 godzin po ostatniej dawce',
				'Unease within 4 hours after the last dose'
			),
			next_sleep: tr(
				'Sen rozpoczęty do 24 godzin po ostatniej dawce i zakończony następnego dnia',
				'Sleep starting within 24 hours after the last dose and ending the next day'
			)
		};
	}
	export function trendResult(m: TrendMetric) {
		if (m.readiness !== 'ready' || m.difference == null || m.uncertainty == null)
			return tr('Za mało danych', 'Too little data');
		const unit = m.unit === 'pp' ? tr('p.p.', 'pp') : comparisonUnit(m.unit);
		return (
			formatDelta(m.difference) +
			' ' +
			unit +
			' · ' +
			tr('błąd standardowy', 'standard error') +
			' ' +
			formatNumber(m.uncertainty) +
			' ' +
			unit
		);
	}
</script>

<script lang="ts">
	import { Disclosure } from '@smykla-skalski/sui';
	import { type JournalTrend } from '$lib/comparisons';
	import { formatDate } from '$lib/format';

	import { serverText } from '$lib/serverText';
	let { trend, contrast, prior }: { trend: JournalTrend; contrast: string; prior?: JournalTrend } =
		$props();

	function mean(n: number | undefined, m: TrendMetric) {
		return n == null
			? '—'
			: formatNumber(n) + ' ' + (m.unit === 'pp' ? '%' : comparisonUnit(m.unit));
	}
	function previous(m: TrendMetric) {
		return prior?.metrics.find((p) => p.id === m.id && p.unit === m.unit && p.window === m.window);
	}
</script>

{#snippet evidence(m: TrendMetric)}
	<p>
		{tr('Średnie w grupach przed dopasowaniem', 'Group means before matching')} · {mean(
			m.exposure_mean,
			m
		)} / {mean(m.reference_mean, m)}
	</p>
	<p>
		{tr('Dni z wynikiem w grupach', 'Days with outcomes by group')} · {m.exposure_observed}/{m.exposure}
		· {m.reference_observed}/{m.reference}
	</p>
	<p>
		{tr('Dni w okresie', 'Days in period')}
		{m.days} · {tr('wykluczone', 'excluded')}
		{m.excluded} · {tr('bez klasyfikacji', 'unclassified')}
		{m.days - m.excluded - m.exposure - (m.id === 'difficulty' ? 0 : m.reference)}
	</p>
	{#if m.telegram}<p>
			Telegram · {m.telegram === 'off'
				? tr('brak dostępu', 'no access')
				: m.telegram === 'new'
					? tr('tylko nowe wywiady', 'new interviews only')
					: tr('również wcześniejsze wywiady', 'includes past interviews')}
		</p>{/if}
	{#if m.garmin !== undefined}<p>
			Garmin · {m.garmin
				? tr('dostęp do kontekstu', 'context allowed')
				: tr('brak dostępu do kontekstu', 'no context access')}
		</p>{/if}
	{#if m.pairs.length}
		<ul class="tabular-nums">
			{#each m.pairs as p (p.first)}
				<li>
					{formatDate(p.first)} · {mean(p.value, m)} / {#if p.first !== p.second}{formatDate(
							p.second
						)} ·
					{/if}{mean(p.reference, m)}
				</li>
			{/each}
		</ul>
	{/if}
{/snippet}

<div class="grid gap-3 text-sm">
	<p>{serverText(contrast)}</p>
	{#if trend.metrics.some((m) => m.id === 'yawned')}
		<p>
			{tr(
				'Kofeina dziennie ≥100 mg a poniżej 100 mg, w tym zapisane 0 mg. Liczy się ostatnia dodatnia dawka lub ostatnie zero w dniu z samymi zerami. Sprawdzamy pierwszą późniejszą odpowiedź tego dnia albo kolejny sen. Dni z nieznaną dawką',
				'Daily caffeine ≥100 mg versus under 100 mg, including logged 0 mg. Use the last positive dose or the last zero on zero-only days. Check the first later same-day answer or subsequent sleep. Days with unknown dose'
			)} · {trend.unknown_dose}
		</p>
		<p>
			{tr('Osobne zgłoszenia ziewania', 'Separate yawning events')}
			{trend.spontaneous} · {tr('znudzenie', 'bored')}
			{trend.bored}/{trend.bored_known} · {tr('senność 4–5', 'sleepiness 4–5')}
			{trend.sleepy}/{trend.sleepy_known}
		</p>
	{/if}
	{#if trend.metrics.some((m) => m.id === 'mood_change')}
		<p>
			{tr('Wpisy z gonitwą myśli', 'Entries with racing thoughts')}
			{trend.racing} · {tr('w tym z impulsywnymi decyzjami', 'also reporting impulsive decisions')}
			{trend.impulsive}. {tr(
				'Brak zaznaczenia nie wyklucza impulsów.',
				'An unchecked signal leaves impulsivity unknown.'
			)}
		</p>
	{/if}
	{#each trend.metrics.map((m) => ({ m, before: previous(m) })) as { m, before } (m.id)}
		<div class="grid gap-1">
			<h4 class="font-semibold">{trendLabels()[m.id]}</h4>
			<p>{trendResult(m)} · {tr('pary', 'pairs')} {m.pairs.length}</p>
			{#if before}<p class="text-secondary">
					{tr('Poprzednio', 'Before')} · {trendResult(before)} · {tr('pary', 'pairs')}
					{before.pairs.length}
				</p>{/if}
			<Disclosure summary={tr('Grupy i daty', 'Groups and dates')}>
				<div class="grid gap-1 text-secondary">
					{@render evidence(m)}
					{#if before}<strong>{tr('Poprzednio', 'Before')}</strong>{@render evidence(before)}{/if}
				</div>
			</Disclosure>
		</div>
	{/each}
	<p class="text-secondary">
		{tr(
			'Stałe okna i rutynowe oceny. Pomijamy dni ze sprzecznymi danymi lub niepewnym czasem. Brak odpowiedzi nie oznacza „nie”. Różnica w parach to pierwszy wynik minus drugi. Potrzeba 4 par i wyników dla co najmniej połowy każdej grupy. Braki, zmiany rytmu i przypadek mogą wpływać na wynik. Porównanie nie wskazuje przyczyny.',
			'Fixed windows and routine ratings. Conflicts and uncertain timing can exclude days. Missing answers do not count as “no”. Each paired difference is the first value minus the second. Needs 4 pairs and outcomes for at least half of each group. Missing entries, routine changes and chance can affect results. Comparisons do not show cause.'
		)}
	</p>
</div>
