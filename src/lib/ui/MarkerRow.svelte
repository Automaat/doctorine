<script lang="ts">
	import { Pill } from '@smykla-skalski/sui';
	import { formatDate, formatDelta } from '$lib/format';
	import { tr } from '$lib/i18n';
	import { change, flagName, rangeText, resultText, type Marker } from '$lib/markers';
	import RangeBar from './RangeBar.svelte';

	let { marker }: { marker: Marker } = $props();

	const point = $derived(marker.latest);
	const result = $derived(point.result);
	const range = $derived(rangeText(result));
	const delta = $derived(change(marker));
	const drawable = $derived(
		result.value_numeric !== null &&
			(result.reference_min !== null || result.reference_max !== null)
	);
</script>

<!--
@component
One lab marker on one line: its latest value, where that stands in the reference range, and when it
was taken. The row opens the marker's history.
-->
<li class="row">
	<a href={`/results/${marker.key}`}>
		<span class="name"
			>{marker.name}
			{#if point.flag}<Pill tone="danger">{flagName(point.flag)}</Pill>{/if}</span
		>
		<span class="value"
			><strong>{resultText(result)}</strong>{#if result.unit}{' '}<span class="quiet"
					>{result.unit}</span
				>{/if}</span
		>
		{#if drawable && result.value_numeric !== null}
			<span class="bar">
				<RangeBar
					value={result.value_numeric}
					min={result.reference_min}
					max={result.reference_max}
					flagged={point.flag !== null}
				/>
			</span>
		{/if}
		<span class="range quiet"
			>{range ? `${tr('norma', 'range')} ${range}` : tr('bez normy', 'no range')}</span
		>
		<span class="when quiet"
			>{formatDate(point.date)}{#if delta}<span>, {formatDelta(delta)}</span>{/if}</span
		>
	</a>
</li>

<style>
	.row + :global(.row) {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	a {
		display: grid;
		grid-template:
			'name value bar when' 'name value range when' / minmax(0, 2.2fr) minmax(7rem, 1fr)
			minmax(8rem, 1.4fr) 11rem;
		align-items: center;
		gap: 0 var(--sui-space-4);
		margin-inline: calc(-1 * var(--sui-space-3));
		padding: var(--sui-space-3);
		border-radius: var(--sui-radius-control);
		color: var(--sui-text-primary);
		text-decoration: none;
	}
	a:focus-visible {
		outline: var(--sui-focus-ring-width) solid var(--sui-focus);
		outline-offset: var(--sui-focus-ring-inset);
	}
	a:active {
		background: var(--sui-row-pressed);
	}
	@media (hover: hover) {
		a:hover:not(:active) {
			background: var(--sui-row-hover);
		}
	}
	.bar {
		grid-area: bar;
	}
	.range {
		grid-area: range;
	}
	.name {
		grid-area: name;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--sui-space-1) var(--sui-space-2);
		min-inline-size: 0;
		font-weight: 600;
	}
	.value {
		grid-area: value;
		font-variant-numeric: tabular-nums;
	}
	.value strong {
		font-size: 1.0625rem;
		font-weight: 700;
	}
	.quiet {
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-control);
		font-variant-numeric: tabular-nums;
	}
	.when {
		grid-area: when;
		text-align: end;
	}
	@container list (max-width: 44rem) {
		a {
			grid-template: 'name value' 'bar bar' 'range when' / minmax(0, 1fr) auto;
			row-gap: var(--sui-space-1);
		}
		.value {
			text-align: end;
		}
	}
</style>
