<script lang="ts">
	import { formatDate } from '$lib/format';
	import { tr } from '$lib/i18n';
	import { measureText } from '$lib/metrics';
	import type { Series } from './review';
	import { isSum } from './words';

	let { series }: { series: Series } = $props();

	const days = $derived(series.points.slice(7));
	const sum = $derived(isSum(series.metric));
	const known = $derived(days.flatMap(({ value }) => (value === null ? [] : [value])));
	const low = $derived(sum ? 0 : Math.min(...known));
	const high = $derived(Math.max(...known));

	const share = (value: number) => (high > low ? (value - low) / (high - low) : 0.5);
	const place = (index: number) => (100 * (index + 0.5)) / days.length;
	const line = $derived(
		days
			.flatMap(({ value }, i) =>
				value === null ? [] : [`${place(i)},${100 - 100 * share(value)}`]
			)
			.join(' ')
	);
	const open = $derived(new Set(series.excludedDays));
</script>

<!--
@component
Seven days of one measurement on the week's shared day columns. Daily sums are bars from zero,
levels are dots on a line that crosses days without a value. The page lists the same values as
text, so assistive technology skips the drawing.
-->
<span class="marks" aria-hidden="true">
	{#if !sum && known.length > 1}
		<svg viewBox="0 0 100 100" preserveAspectRatio="none"><polyline points={line} /></svg>
	{/if}
	{#each days as { day, value } (day)}
		<span
			class="slot"
			title={value === null
				? undefined
				: `${formatDate(day, 'weekday')}: ${measureText(value, series.unit)}${open.has(day) ? `, ${tr('dzień jeszcze trwa', 'still in progress')}` : ''}`}
		>
			{#if value !== null}
				<span class={[sum ? 'bar' : 'dot', { open: open.has(day) }]} style:--share={share(value)}
				></span>
			{/if}
		</span>
	{/each}
</span>

<style>
	.marks {
		position: relative;
		display: grid;
		grid-template-columns: repeat(7, minmax(0, 1fr));
		block-size: 2.5rem;
	}
	svg {
		position: absolute;
		inset: 0.375rem 0;
		inline-size: 100%;
		block-size: calc(100% - 0.75rem);
		overflow: visible;
	}
	polyline {
		fill: none;
		stroke: color-mix(in srgb, var(--sui-chart-ink) 45%, transparent);
		stroke-width: 2;
		stroke-linecap: round;
		stroke-linejoin: round;
		vector-effect: non-scaling-stroke;
	}
	.slot {
		position: relative;
		display: flex;
		align-items: end;
		justify-content: center;
	}
	.bar {
		inline-size: min(60%, 1.25rem);
		block-size: max(100% * var(--share), 2px);
		border-radius: 3px 3px 0 0;
		background: var(--sui-chart-ink);
	}
	.dot {
		position: absolute;
		inset-block-end: calc(0.375rem + (100% - 0.75rem) * var(--share));
		inline-size: 0.5rem;
		block-size: 0.5rem;
		margin-block-end: -0.25rem;
		border-radius: 999px;
		background: var(--sui-chart-ink);
		box-shadow: 0 0 0 2px var(--sui-canvas);
	}
	.open {
		opacity: 0.45;
	}
</style>
