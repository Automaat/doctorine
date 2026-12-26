<script lang="ts">
	import { Disclosure, FactList, Pill } from '@smykla-skalski/sui';
	import {
		comparisonNeed,
		comparisonUnit,
		lags,
		outcomes,
		type Comparison
	} from '$lib/comparisons';
	import { formatDate, formatDelta, formatNumber } from '$lib/format';
	import { tr } from '$lib/i18n';
	import { serverText } from '$lib/serverText';
	import Trend from './Trend.svelte';
	import SourceCoverage from './SourceCoverage.svelte';

	let {
		q,
		advice = true
	}: {
		q: Comparison;
		/** Says what the comparison still needs. Off where a heading above already does. */
		advice?: boolean;
	} = $props();

	const needed = 4;
	const locked = $derived(q.readiness === 'locked');
	const unit = $derived(comparisonUnit(q.unit));
	const outcome = $derived(outcomes()[q.outcome] ?? serverText(q.outcome));
	const window = $derived(q.id === 'treatment' ? '' : lags()[q.lag].toLowerCase());
	const direction = $derived(
		!q.difference
			? tr('Średnio bez różnicy', 'No difference on average')
			: q.difference > 0
				? tr('W pierwszej grupie średnio wyżej', 'Higher on average in the first group')
				: tr('W pierwszej grupie średnio niżej', 'Lower on average in the first group')
	);
	const reasons = $derived([
		...new Set(q.missing.filter((reason) => reason !== q.next).map(comparisonNeed))
	]);
	/** One side of a pair. The day itself is enough when the outcome comes from the same day. */
	function side(anchor: string, dates: string[]) {
		const days = dates.map((date) => formatDate(date, 'day')).join(', ');
		return dates.length === 1 && dates[0] === anchor
			? days
			: `${formatDate(anchor, 'day')} → ${days}`;
	}
	const facts = $derived([
		...(q.id === 'treatment'
			? []
			: [
					{
						label: tr('Kiedy sprawdzamy wynik', 'When the outcome counts'),
						value: q.exploratory
							? `${lags()[q.lag]}, ${tr('zwykle', 'usually')} ${lags()[q.primary_lag].toLowerCase()}`
							: lags()[q.lag]
					}
				]),
		...(q.uncertainty == null
			? []
			: [
					{
						label: tr('Błąd standardowy', 'Standard error'),
						value: `${formatNumber(q.uncertainty)} ${unit}`
					}
				]),
		{
			label: tr('Okresy z wynikiem', 'Periods with an outcome'),
			value: `${q.observed_days} ${tr('z', 'of')} ${q.eligible_days}`
		},
		{
			label: tr('Niezależne pary', 'Independent pairs'),
			value: `${q.independent_pairs} (${tr('potrzeba', 'needs')} ${needed})`
		},
		...(q.id === 'treatment'
			? []
			: [
					{
						label: tr('Okresy w grupach', 'Periods in each group'),
						value: `${q.exposure_days} ${tr('i', 'and')} ${q.reference_days}`
					}
				])
	]);
</script>

<!--
@component
One comparison: the difference between two groups of days, or what it still needs. The numbers
behind it and the days that count wait in a disclosure.
-->
{#if q.trend && !locked}
	<article class="result">
		<div class="more grid gap-2">
			<h3>{serverText(q.title)}</h3>
			<Trend trend={q.trend} contrast={q.contrast} />
		</div>
	</article>
{:else}
	<article class="result">
		<div class="copy">
			<h3>
				{serverText(q.title)}
				{#if locked}<Pill>{tr('wymaga zgody', 'needs consent')}</Pill>
				{:else if q.readiness === 'insufficient'}
					{#if advice}<Pill>{tr('za mało danych', 'not enough data')}</Pill>
					{:else if q.independent_pairs < needed}
						<Pill>{q.independent_pairs} {tr(`z ${needed} par`, `of ${needed} pairs`)}</Pill>
					{/if}
				{/if}
				{#if q.exploratory}<Pill tone="info">{tr('eksploracyjne', 'exploratory')}</Pill>{/if}
			</h3>
			<p class="text-sm text-secondary">{serverText(q.contrast)}</p>
			{#if advice && q.readiness !== 'ready'}<p class="text-sm">{comparisonNeed(q.next)}</p>{/if}
		</div>
		{#if !locked && q.difference != null}
			<div class="outcome">
				<p class="figure">{formatDelta(q.difference)} <span>{unit}</span></p>
				<p class="text-sm">
					{outcome}{#if window}, {window}{/if}
				</p>
				<p class="text-sm text-secondary">{direction}</p>
			</div>
		{/if}
		{#if !locked}
			<div class="more">
				<Disclosure summary={tr('Szczegóły', 'Details')}>
					<div class="grid max-w-prose gap-4">
						<FactList layout="rows" {facts} />
						{#if reasons.length}
							<ul class="text-sm text-secondary">
								{#each reasons as reason (reason)}<li>{reason}</li>{/each}
							</ul>
						{/if}
						{#if !q.private && q.source_coverage}
							<SourceCoverage days={q.source_coverage} question={q.id} />
						{/if}
						{#if q.pairs.length}
							<div class="grid gap-2">
								<h4 class="font-semibold">{tr('Dni, które się liczą', 'Days that count')}</h4>
								<ul class="pairs text-sm text-secondary tabular-nums">
									{#each q.pairs as pair (pair.exposed + pair.reference)}
										<li>
											{side(pair.exposed, pair.exposure_dates)}
											{tr('i', 'and')}
											{side(pair.reference, pair.reference_dates)}
										</li>
									{/each}
								</ul>
							</div>
						{/if}
					</div>
				</Disclosure>
			</div>
		{/if}
	</article>
{/if}

<style>
	.result {
		display: grid;
		grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
		gap: var(--sui-space-2) var(--sui-space-6);
		padding-block: var(--sui-space-4);
	}
	.copy,
	.outcome {
		display: grid;
		align-content: start;
		gap: var(--sui-space-1);
		min-inline-size: 0;
	}
	.copy:nth-last-child(2) {
		grid-column: 1 / -1;
	}
	.more {
		grid-column: 1 / -1;
	}
	h3 {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--sui-space-1) var(--sui-space-2);
		font-weight: 600;
	}
	.figure {
		font-size: 1.625rem;
		font-weight: 700;
		line-height: 2rem;
		letter-spacing: -0.015em;
		font-variant-numeric: tabular-nums;
	}
	.figure span {
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-body);
		font-weight: 500;
		letter-spacing: 0;
	}
	.pairs {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(100%, 12rem), 1fr));
		gap: var(--sui-space-1) var(--sui-space-4);
	}
	@media (max-width: 47.9375rem) {
		.result {
			grid-template-columns: minmax(0, 1fr);
		}
	}
</style>
