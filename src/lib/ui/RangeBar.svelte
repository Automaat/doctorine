<script lang="ts">
	let {
		value,
		min,
		max,
		flagged = false
	}: { value: number; min: number | null; max: number | null; flagged?: boolean } = $props();

	const bounds = $derived.by(() => {
		const low = min ?? Math.min(0, value, max ?? 0);
		const high = max ?? Math.max(value, low * 1.6, low + 1);
		const span = high - low || Math.abs(high) || 1;
		const from = Math.min(min === null ? low : low - span * 0.4, value - span * 0.08);
		const to = Math.max(high + span * 0.4, value + span * 0.08);
		return { from, size: to - from };
	});
	const place = (at: number) => `${(100 * (at - bounds.from)) / bounds.size}%`;
	const start = $derived(min === null ? '0%' : place(min));
	const end = $derived(max === null ? '100%' : place(max));
</script>

<!--
@component
A number line for one result: the band is the reference range and the dot is the value. It repeats
what the words beside it say, so it is hidden from assistive technology.
-->
<span class="range" aria-hidden="true">
	<span class="band" style:inset-inline-start={start} style:inline-size="calc({end} - {start})"
	></span>
	<span class={['dot', { flagged }]} style:inset-inline-start={place(value)}></span>
</span>

<style>
	.range {
		display: block;
		position: relative;
		block-size: 0.875rem;
		min-inline-size: 5rem;
	}
	.range::before {
		content: '';
		position: absolute;
		inset-inline: 0;
		inset-block-start: 50%;
		block-size: 0.25rem;
		translate: 0 -50%;
		border-radius: 999px;
		background: var(--sui-surface-inset);
	}
	.band {
		position: absolute;
		inset-block-start: 50%;
		block-size: 0.25rem;
		translate: 0 -50%;
		border-radius: 999px;
		background: color-mix(in srgb, var(--sui-success) 55%, var(--sui-surface-base));
	}
	.dot {
		position: absolute;
		inset-block-start: 50%;
		inline-size: 0.75rem;
		block-size: 0.75rem;
		translate: -50% -50%;
		border: 2px solid var(--sui-surface-base);
		border-radius: 999px;
		background: var(--sui-success);
	}
	.dot.flagged {
		border-radius: 2px;
		rotate: 45deg;
		background: var(--sui-danger);
	}
	:dir(rtl) > .dot {
		translate: 50% -50%;
	}
	@media (forced-colors: active) {
		.band {
			background: GrayText;
		}
		.dot,
		.dot.flagged {
			background: CanvasText;
		}
	}
</style>
