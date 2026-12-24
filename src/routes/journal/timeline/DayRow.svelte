<script lang="ts">
	import { FactList, Pill } from '@smykla-skalski/sui';
	import { formatDate, formatNumber } from '$lib/format';
	import { tr } from '$lib/i18n';
	import { sourceName } from '$lib/metrics';
	import { contexts } from '../journal';
	import { conflictName, dayFacts, type Day } from './timeline';

	let { day }: { day: Day } = $props();
	const facts = $derived(dayFacts(day));
	const marked = $derived(
		!!(day.labels?.length || day.after_return?.length || day.conflicts?.length)
	);
	const empty = $derived(!facts.length && !marked && !day.signals?.length);
</script>

<!--
@component
One local day on a line or two: how it was marked, how it was rated and what devices measured. A day
with nothing recorded stays almost silent.
-->
<li class={['day', { empty }]}>
	<h3>{formatDate(day.day, 'weekday')}</h3>
	<div class="body">
		{#if marked}
			<div class="marks">
				{#each day.labels ?? [] as label (label)}<Pill>{contexts()[label] ?? label}</Pill>{/each}
				{#each day.after_return ?? [] as n (n)}
					<Pill tone="info">{tr(`${n}. dzień po powrocie`, `Day ${n} after return`)}</Pill>
				{/each}
				{#if day.conflicts?.length}
					<Pill tone="warning"
						>{tr('Sprzeczne dane', 'Conflicting data')}: {day.conflicts
							.map(conflictName)
							.join(', ')}</Pill
					>
				{/if}
			</div>
		{/if}
		{#if facts.length}<FactList {facts} />{/if}
		{#each day.signals ?? [] as signal (signal.source + signal.label)}
			<p class="text-sm text-secondary">
				{#if signal.presence}
					Home Assistant · {tr('seria', 'series')}
					{signal.source.split(':')[1]}
					· {tr('obserwacje w domu', 'observed home')}
					{formatNumber(signal.presence.home_seconds)} s · {tr('poza domem', 'observed away')}
					{formatNumber(signal.presence.away_seconds)} s
					{#if signal.presence.gap_seconds > 0}
						· {tr('częściowe dane, brak', 'partial coverage, missing')}
						{formatNumber(signal.presence.gap_seconds)} s
					{/if}
				{:else}
					{sourceName(signal.source)}: {tr('możliwe', 'possibly')}
					{(contexts()[signal.label] ?? signal.label).toLowerCase()}{#if signal.as_of !== day.day}, {tr(
							'dane z',
							'data from'
						)}
						{formatDate(signal.as_of, 'day')}{/if}{/if}
			</p>
		{/each}
		{#if empty}<p class="text-muted">{tr('brak danych', 'no data')}</p>{/if}
	</div>
</li>

<style>
	.day {
		display: grid;
		grid-template-columns: 8rem minmax(0, 1fr);
		gap: var(--sui-space-2) var(--sui-space-4);
		padding-block: var(--sui-space-3);
	}
	.day + :global(.day) {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	h3 {
		font-weight: 600;
	}
	.empty h3 {
		color: var(--sui-text-secondary);
		font-weight: 400;
	}
	.body {
		display: grid;
		gap: var(--sui-space-2);
		min-inline-size: 0;
	}
	.marks {
		display: flex;
		flex-wrap: wrap;
		gap: var(--sui-space-1) var(--sui-space-2);
	}
	@media (max-width: 47.9375rem) {
		.day:not(.empty) {
			grid-template-columns: minmax(0, 1fr);
		}
	}
</style>
