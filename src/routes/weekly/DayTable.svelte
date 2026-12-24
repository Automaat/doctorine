<script lang="ts">
	import { Icon, VisuallyHidden } from '@smykla-skalski/sui';
	import { formatDate, missing } from '$lib/format';
	import type { Night } from '$lib/homeAssistant';
	import { tr } from '$lib/i18n';
	import { measure, unitName } from '$lib/metrics';
	import DayDetail from './DayDetail.svelte';
	import type { Series } from './review';
	import { columnName } from './words';

	let {
		days,
		from,
		series,
		nights,
		today,
		choose
	}: {
		/** The days to list, newest first. */
		days: string[];
		/** The place of the oldest listed day within each series. */
		from: number;
		series: Series[];
		nights: Night[] | null;
		today: string;
		choose: (day: string, id: string) => void;
	} = $props();

	let open = $state<Record<string, boolean>>({});
	const columns = $derived(series.length + 1);
</script>

<!--
@component
One row per day and one column per measurement. A row opens to that day's sources, gaps, bedroom
air and other weigh-ins. A narrow table drops columns, which the opened day still lists.
-->
<div class="days">
	<table>
		<thead>
			<tr>
				<th scope="col"><VisuallyHidden>{tr('Dzień', 'Day')}</VisuallyHidden></th>
				{#each series as item (item.label)}
					<th scope="col" data-metric={item.metric}
						>{columnName(item)}{#if unitName(item.unit) && item.unit !== 'min'}{' '}<span
								class="unit">{unitName(item.unit)}</span
							>{/if}</th
					>
				{/each}
			</tr>
		</thead>
		{#each days as day, i (day)}
			{const index = $derived(from + days.length - 1 - i)}
			{const changed = $derived(series.some(({ points }) => points[index].changed))}
			<tbody id={`day-${day}`}>
				<tr class="day">
					<th scope="row">
						<button
							type="button"
							aria-expanded={!!open[day]}
							aria-controls={`detail-${day}`}
							onclick={() => (open[day] = !open[day])}
						>
							<span class="chevron"><Icon name="chevron-right" size="xs" /></span>
							<span
								>{formatDate(day, 'weekday')}{#if day === today}<span class="note"
										>{tr('dziś', 'today')}</span
									>{/if}{#if changed}<span class="note">{tr('inne źródło', 'new source')}</span
									>{/if}</span
							>
						</button>
					</th>
					{#each series as item (item.label)}
						{const value = $derived(item.points[index].value)}
						<td data-metric={item.metric} class={{ empty: value === null }}
							>{#if value === null}<span aria-hidden="true">{missing}</span><VisuallyHidden
									>{tr('brak danych', 'no data')}</VisuallyHidden
								>{:else}{measure(value, item.unit).figure}{/if}</td
						>
					{/each}
				</tr>
				<tr id={`detail-${day}`} hidden={!open[day]}>
					<td class="detail" colspan={columns}>
						{#if open[day]}
							<DayDetail
								{day}
								{index}
								{series}
								night={nights?.find((night) => night.day === day)}
								{choose}
							/>
						{/if}
					</td>
				</tr>
			</tbody>
		{/each}
	</table>
</div>

<style>
	.days {
		container: days / inline-size;
	}
	table {
		inline-size: 100%;
		font-variant-numeric: tabular-nums;
	}
	thead th {
		padding: 0 0 var(--sui-space-2) var(--sui-space-3);
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-control);
		font-weight: 600;
		line-height: 1.125rem;
		text-align: end;
		vertical-align: bottom;
	}
	.unit {
		display: block;
		font-weight: 400;
	}
	tbody {
		scroll-margin-block-start: 4rem;
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	.day {
		position: relative;
	}
	.day td {
		padding-inline-start: var(--sui-space-3);
		text-align: end;
		white-space: nowrap;
	}
	.empty {
		color: var(--sui-text-secondary);
	}
	thead th:first-child {
		inline-size: 9.5rem;
	}
	.day th {
		white-space: nowrap;
		font-weight: 600;
		text-align: start;
	}
	button {
		display: flex;
		align-items: center;
		gap: var(--sui-space-2);
		inline-size: 100%;
		min-block-size: 2.75rem;
		text-align: start;
		cursor: pointer;
	}
	button::after {
		content: '';
		position: absolute;
		inset: 0 calc(-1 * var(--sui-space-2));
		border-radius: var(--sui-radius-control);
	}
	button:focus-visible {
		outline: none;
	}
	button:focus-visible::after {
		outline: var(--sui-focus-ring-width) solid var(--sui-focus);
		outline-offset: var(--sui-focus-ring-inset);
	}
	button:active::after {
		background: var(--sui-row-pressed);
	}
	@media (hover: hover) {
		button:hover:not(:active)::after {
			background: var(--sui-row-hover);
		}
	}
	.chevron {
		flex: none;
		color: var(--sui-text-muted);
	}
	[aria-expanded='true'] .chevron {
		rotate: 90deg;
	}
	.note {
		display: block;
		color: var(--sui-text-secondary);
		font-size: 0.75rem;
		font-weight: 400;
		line-height: 1rem;
	}
	.detail {
		padding: var(--sui-space-1) 0 var(--sui-space-4) calc(var(--sui-icon-xs) + var(--sui-space-2));
	}
	@container days (min-width: 52.01rem) {
		table {
			table-layout: fixed;
		}
	}
	@container days (max-width: 52rem) {
		[data-metric='stress'],
		[data-metric='session'] {
			display: none;
		}
	}
	@container days (max-width: 40rem) {
		[data-metric='body_battery'],
		[data-metric='weight'] {
			display: none;
		}
	}
	@container days (max-width: 19rem) {
		[data-metric='resting_heart_rate'] {
			display: none;
		}
	}
	@container days (max-width: 30rem) {
		[data-metric='hrv'] {
			display: none;
		}
		thead th:first-child {
			inline-size: auto;
		}
		.day td,
		thead th {
			padding-inline-start: var(--sui-space-2);
		}
	}
</style>
