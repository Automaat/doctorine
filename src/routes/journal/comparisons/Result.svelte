<script lang="ts">
	import { lags, outcomes, type Comparison } from '$lib/comparisons';
	import SourceCoverage, { type SourceDays } from './SourceCoverage.svelte';
	let { q }: { q: Comparison & { source_coverage?: SourceDays } } = $props();
	const number = new Intl.NumberFormat('pl', {
		maximumFractionDigits: 2,
		signDisplay: 'exceptZero'
	});
</script>

<article class="min-w-0 space-y-3 rounded-xl border p-4">
	<header class="flex flex-wrap items-baseline justify-between gap-2">
		<h3 class="font-semibold">{q.title}</h3>
		<span class="text-sm"
			>{q.readiness === 'locked'
				? 'Wymaga zgody'
				: q.readiness === 'ready'
					? 'Gotowe'
					: 'za mało danych'}</span
		>
	</header>
	<p>{q.contrast} → {outcomes[q.outcome] ?? q.outcome}</p>
	{#if q.id !== 'treatment'}
		<p class="text-sm">
			{q.exploratory ? 'Eksploracyjne' : 'Główne'} · {lags[q.lag]}
			{#if q.exploratory}
				· Okno główne — {lags[q.primary_lag]}{/if}
		</p>
	{/if}
	{#if q.readiness !== 'locked'}
		{#if q.difference != null}
			<p class="text-lg font-semibold">Różnica {number.format(q.difference)} {q.unit}</p>
			{#if q.uncertainty != null}<p>
					Błąd standardowy {q.uncertainty.toLocaleString('pl', { maximumFractionDigits: 2 })}
					{q.unit}
				</p>{/if}
		{/if}
		<p class="text-sm">
			Pokrycie {q.observed_days}/{q.eligible_days} · Niezależne pary {q.independent_pairs}
			{#if q.id !== 'treatment'}
				· Grupy {q.exposure_days} / {q.reference_days}{/if}
		</p>
		{#if !q.private && q.source_coverage}
			<SourceCoverage days={q.source_coverage} question={q.id} />
		{/if}
	{/if}
	<p class="text-sm">{q.next}</p>
	{#each q.missing.filter((m) => m !== q.next) as reason}<p class="text-sm">{reason}</p>{/each}
	{#if q.pairs.length}
		<details>
			<summary class="cursor-pointer">Które dni się liczą?</summary>
			<ul class="mt-2 space-y-2 text-sm">
				{#each q.pairs as pair}
					<li>
						{pair.exposed} → {pair.exposure_dates.join(', ')}<br />Odniesienie {pair.reference} → {pair.reference_dates.join(
							', '
						)}
					</li>
				{/each}
			</ul>
		</details>
	{/if}
</article>
