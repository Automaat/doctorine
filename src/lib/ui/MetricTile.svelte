<script lang="ts">
	import Sparkline from './Sparkline.svelte';

	let {
		href,
		label,
		figure,
		unit = '',
		when,
		note,
		values = []
	}: {
		href: string;
		label: string;
		figure: string;
		unit?: string;
		/** The day the figure belongs to, such as "wczoraj". */
		when: string;
		/** One line that puts the figure in context, such as the weekly average. */
		note?: string;
		values?: (number | null)[];
	} = $props();
</script>

<!--
@component
One measurement at a glance: its latest figure, the day it was taken, a line of context and the
shape of recent days. The whole tile opens the measurement's history.
-->
<a class="tile" {href}>
	<span class="head"><span class="label">{label}</span> <span class="when">{when}</span></span>
	<span class="figure"
		>{figure}{#if unit}<span class="unit">{' '}{unit}</span>{/if}</span
	>
	{#if note}<span class="note">{note}</span>{/if}
	<Sparkline {values} />
</a>

<style>
	.tile {
		display: flex;
		flex-direction: column;
		gap: var(--sui-space-1);
		min-inline-size: 0;
		padding: var(--sui-space-4);
		border: var(--sui-stroke) solid var(--sui-border-subtle);
		border-radius: var(--sui-radius-surface);
		background: var(--sui-surface-base);
		color: var(--sui-text-primary);
		text-decoration: none;
	}
	.tile:focus-visible {
		outline: var(--sui-focus-ring-width) solid var(--sui-focus);
		outline-offset: var(--sui-focus-ring-offset);
	}
	.tile:active {
		background: var(--sui-interactive-pressed);
	}
	@media (hover: hover) {
		.tile:hover:not(:active) {
			border-color: var(--sui-control-border-hover);
		}
	}
	.head {
		display: flex;
		flex-wrap: wrap;
		justify-content: space-between;
		gap: 0 var(--sui-space-2);
		font-size: var(--sui-font-size-control);
		line-height: 1.25rem;
	}
	.label {
		font-weight: 600;
	}
	.when,
	.note {
		color: var(--sui-text-secondary);
	}
	.figure {
		font-size: 1.625rem;
		font-weight: 700;
		line-height: 2rem;
		letter-spacing: -0.015em;
		font-variant-numeric: tabular-nums;
	}
	.unit {
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-body);
		font-weight: 500;
		letter-spacing: 0;
	}
	.note {
		font-size: var(--sui-font-size-control);
		line-height: 1.25rem;
	}
	.tile > :global(.spark) {
		inset-block-start: var(--sui-space-1);
	}
	@media (max-width: 47.9375rem) {
		.tile {
			padding: var(--sui-space-3);
		}
		.head {
			flex-direction: column;
		}
		.figure {
			font-size: 1.375rem;
			line-height: 1.75rem;
		}
	}
</style>
