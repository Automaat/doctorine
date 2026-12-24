<script lang="ts">
	let { label, value }: { label: string; value: number } = $props();
	const steps = [1, 2, 3, 4, 5];
</script>

<!--
@component
A saved rating, as words and as five marks, so a day can be read without counting.
-->
<span class="score">
	<span class="label">{label}</span>
	<span class="marks" aria-hidden="true"
		>{#each steps as step (step)}<span class={{ filled: step <= value }}></span>{/each}</span
	>
	<span class="value"><strong>{value}</strong>/5</span>
</span>

<style>
	.score {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto 2rem;
		align-items: center;
		gap: var(--sui-space-3);
		min-inline-size: 0;
		line-height: 1.25rem;
	}
	.marks {
		display: flex;
		gap: 0.1875rem;
	}
	.marks > span {
		inline-size: 0.875rem;
		block-size: 0.375rem;
		border-radius: var(--sui-radius-pill);
		background: var(--sui-surface-inset);
		box-shadow: inset 0 0 0 var(--sui-stroke) var(--sui-border-subtle);
	}
	.marks > .filled {
		background: var(--sui-brand-action);
		box-shadow: none;
	}
	.value {
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-control);
		font-variant-numeric: tabular-nums;
	}
	.value strong {
		color: var(--sui-text-primary);
		font-weight: 600;
	}
	@media (max-width: 22.5rem) {
		.marks > span {
			inline-size: 0.5rem;
		}
	}
	@container (max-width: 17rem) {
		.marks > span {
			inline-size: 0.5rem;
		}
	}
	@container (max-width: 14rem) {
		.score {
			grid-template-columns: minmax(0, 1fr) 2rem;
			gap: var(--sui-space-1);
		}
		.label {
			overflow-wrap: anywhere;
		}
		.marks {
			display: none;
		}
	}
</style>
