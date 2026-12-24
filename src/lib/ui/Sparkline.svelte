<script lang="ts">
	let { values }: { values: (number | null)[] } = $props();

	const known = $derived(values.filter((value) => value !== null));
	const low = $derived(Math.min(...known));
	const span = $derived(Math.max(...known) - low || 1);
	const points = $derived(
		values.flatMap((value, index) =>
			value === null
				? []
				: [
						{
							x: (100 * index) / Math.max(values.length - 1, 1),
							y: 100 - (100 * (value - low)) / span
						}
					]
		)
	);
	const last = $derived(points.at(-1));
</script>

<!--
@component
The shape of recent values, without axes. The figures stand beside it, so it is hidden from
assistive technology. Days without a value are bridged, never drawn as zero.
-->
{#if points.length > 1 && last}
	<span class="spark" aria-hidden="true">
		<svg viewBox="0 0 100 100" preserveAspectRatio="none">
			<polyline points={points.map(({ x, y }) => `${x},${y}`).join(' ')} />
		</svg>
		<span class="end" style:left={`${last.x}%`} style:top={`${last.y}%`}></span>
	</span>
{/if}

<style>
	.spark {
		display: block;
		position: relative;
		block-size: 2.25rem;
		margin: auto 0.25rem 0.25rem;
	}
	svg {
		display: block;
		inline-size: 100%;
		block-size: 100%;
		overflow: visible;
	}
	polyline {
		fill: none;
		stroke: color-mix(in srgb, var(--sui-chart-ink) 60%, transparent);
		stroke-width: 2;
		stroke-linecap: round;
		stroke-linejoin: round;
		vector-effect: non-scaling-stroke;
	}
	.end {
		position: absolute;
		inline-size: 0.5rem;
		block-size: 0.5rem;
		translate: -50% -50%;
		border-radius: 999px;
		background: var(--sui-chart-ink);
	}
</style>
