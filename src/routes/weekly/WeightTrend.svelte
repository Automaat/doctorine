<script lang="ts">
	import { format, type Series } from './review';

	let { series }: { series: Series } = $props();
	const days = $derived(series.points.slice(7));
	const known = $derived(days.flatMap((p) => (p.value === null ? [] : [p.value])));
	const low = $derived(Math.min(...known));
	const high = $derived(Math.max(...known));

	function y(value: number) {
		return low === high ? 32 : 54 - (44 * (value - low)) / (high - low);
	}
</script>

{#if known.length}
	<div class="pt-4">
		<h3 class="font-semibold">Daily weight · kg</h3>
		<svg class="w-full max-h-32" viewBox="0 0 350 64" preserveAspectRatio="none" aria-hidden="true">
			{#each days as point, i}
				{const x = $derived(25 + i * 50)}
				{const previous = $derived(days[i - 1]?.value)}
				<line x1={x} x2={x} y1="4" y2="60" class="stroke-surface-200" />
				{#if point.value !== null}
					{#if previous != null}
						<line
							x1={x - 50}
							x2={x}
							y1={y(previous)}
							y2={y(point.value)}
							class="stroke-primary-600"
							stroke-width="2"
						/>
					{/if}
					<circle cx={x} cy={y(point.value)} r="3" class="fill-primary-700" />
				{/if}
			{/each}
		</svg>
		<div class="grid grid-cols-7 text-center text-xs tabular-nums">
			{#each days as point}
				<a
					href={'#day-' + point.day}
					class="min-h-11"
					aria-label={point.day + ' · ' + format(point.value, 'kg')}
				>
					<strong>{format(point.value, 'count')}</strong>
					<span class="block text-surface-600 underline">{point.day.slice(5)}</span>
				</a>
			{/each}
		</div>
	</div>
{/if}
