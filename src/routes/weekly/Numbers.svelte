<script lang="ts">
	import { Link, Section, VisuallyHidden } from '@smykla-skalski/sui';
	import { tr } from '$lib/i18n';
	import { measure, metricName } from '$lib/metrics';
	import type { Series, Sync } from './review';
	import WeekMarks from './WeekMarks.svelte';
	import { changeText, connections, weekdayLetters } from './words';

	let { series, health }: { series: Series[]; health: Sync[] | null } = $props();

	const days = $derived(series[0].points.slice(7));
	const late = $derived([
		...new Set(
			connections(health ?? [])
				.flatMap((group) => group.late)
				.filter(({ state }) => state !== 'unsupported')
				.map(({ metric }) => metricName(metric))
		)
	]);
</script>

<Section
	title={tr('Tydzień w liczbach', 'The week in numbers')}
	description={tr(
		'Średnia dzienna i zmiana wobec poprzedniego tygodnia',
		'Daily average and the change from the week before'
	)}
>
	<div class="numbers">
		<div class="row days" aria-hidden="true">
			<span class="marks">
				{#each days as { day } (day)}<span>{weekdayLetters(day)}</span>{/each}
			</span>
		</div>
		<ul role="list">
			{#each series as item (item.label)}
				{const average = $derived(measure(item.current.value, item.unit))}
				{const change = $derived(changeText(item))}
				<li class="row">
					<span class="name">{metricName(item.metric, item.definition)}</span>
					<span class="average"
						><strong>{average.figure}</strong>{#if average.unit}{' '}<span class="quiet"
								>{average.unit}</span
							>{/if}</span
					>
					<span class="change quiet"
						>{#if change}<VisuallyHidden>{tr('zmiana', 'change')}</VisuallyHidden>
							{change}{:else if item.current.value !== null}{tr(
								'brak porównania',
								'nothing to compare'
							)}{/if}</span
					>
					<span class="marks"><WeekMarks series={item} /></span>
				</li>
			{/each}
		</ul>
	</div>
	{#if late.length}
		<p class="mt-3 text-sm text-secondary">
			{tr('Dane się spóźniają', 'Data is running late')} · {late.join(', ')}.
			<Link href="/settings/connections">{tr('Sprawdź połączenia', 'Check connections')}</Link>
		</p>
	{/if}
</Section>

<style>
	.numbers {
		container: numbers / inline-size;
	}
	.row {
		display: grid;
		grid-template: 'name average change marks' / minmax(0, 14rem) 7rem 9rem minmax(0, 1fr);
		align-items: center;
		gap: 0 var(--sui-space-4);
		padding-block: var(--sui-space-2);
	}
	li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	.days {
		padding-block: 0;
	}
	.days .marks {
		display: grid;
		grid-template-columns: repeat(7, minmax(0, 1fr));
		color: var(--sui-text-secondary);
		font-size: 0.75rem;
		line-height: 1rem;
		white-space: nowrap;
	}
	.days .marks > span {
		justify-self: center;
	}
	.name {
		grid-area: name;
		font-weight: 600;
	}
	.average {
		grid-area: average;
		font-variant-numeric: tabular-nums;
		text-align: end;
	}
	.average strong {
		font-size: 1.125rem;
		font-weight: 700;
	}
	.change {
		grid-area: change;
		font-variant-numeric: tabular-nums;
	}
	.marks {
		grid-area: marks;
	}
	.quiet {
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-control);
	}
	@container numbers (max-width: 44rem) {
		.row {
			grid-template: 'name name marks' 'average change marks' / auto minmax(0, 1fr) minmax(0, 42%);
			column-gap: var(--sui-space-3);
		}
		.average {
			text-align: start;
		}
	}
	@container numbers (max-width: 19rem) {
		.row {
			grid-template-columns: auto minmax(0, 1fr) minmax(0, 46%);
		}
		.days .marks {
			font-size: 0.6875rem;
		}
	}
</style>
