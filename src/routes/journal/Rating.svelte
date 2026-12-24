<script lang="ts">
	import { tr } from '$lib/i18n';
	import { anchors, scales } from './journal';

	const uid = $props.id();

	let {
		field,
		label,
		value = $bindable(),
		required = false
	}: {
		field: string;
		label?: string;
		value?: number;
		required?: boolean;
	} = $props();

	const steps = [1, 2, 3, 4, 5];
	const name = $derived(label ?? scales()[field]);
	const ends = $derived(anchors()[field]);
	let group = $state<HTMLElement | null>(null);

	function meaning(step: number) {
		if (step === 1) return `1, ${ends[0]}`;
		return step === 5 ? `5, ${ends[1]}` : String(step);
	}

	function clear() {
		value = undefined;
		group?.querySelector('input')?.focus();
	}
</script>

<!--
@component
One question answered from 1 to 5 with a single tap. The words under the row say what both ends
mean. An optional answer can be taken back.
-->
<div class="rating">
	<div class="head">
		<span id={`${uid}-name`} class="name">{name}</span>
		{#if !required}
			<button
				type="button"
				class="clear"
				hidden={value === undefined}
				aria-label={`${tr('Wyczyść', 'Clear')}: ${name}`}
				onclick={clear}>{tr('Wyczyść', 'Clear')}</button
			>
		{/if}
	</div>
	<div
		class="steps"
		role="radiogroup"
		aria-labelledby={`${uid}-name`}
		aria-required={required}
		bind:this={group}
	>
		{#each steps as step (step)}
			<label>
				<input
					type="radio"
					name={uid}
					value={step}
					aria-label={meaning(step)}
					{required}
					bind:group={value}
				/>
				<span aria-hidden="true">{step}</span>
			</label>
		{/each}
	</div>
	<div class="ends" aria-hidden="true"><span>{ends[0]}</span><span>{ends[1]}</span></div>
</div>

<style>
	.rating {
		display: grid;
		gap: var(--sui-space-2);
		min-inline-size: 0;
	}
	.head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--sui-space-2);
		min-block-size: 1.5rem;
	}
	.name {
		font-weight: 600;
	}
	.clear {
		position: relative;
		border-radius: var(--sui-radius-control);
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-control);
		cursor: pointer;
	}
	.clear::after {
		position: absolute;
		inset: -0.75rem;
		content: '';
	}
	.clear:hover {
		color: var(--sui-text-primary);
		text-decoration: underline;
	}
	.clear:focus-visible {
		outline: var(--sui-focus-ring-width) solid var(--sui-focus);
		outline-offset: var(--sui-focus-ring-offset);
	}
	.steps {
		display: grid;
		grid-template-columns: repeat(5, minmax(0, 1fr));
		gap: var(--sui-space-2);
	}
	label {
		position: relative;
		cursor: pointer;
	}
	input {
		position: absolute;
		inset: 0;
		margin: 0;
		opacity: 0;
		cursor: inherit;
	}
	label > span {
		display: grid;
		place-items: center;
		min-block-size: 3rem;
		border: var(--sui-stroke) solid var(--sui-control-border);
		border-radius: var(--sui-radius-surface);
		background: var(--sui-control-bg);
		font-size: 1.125rem;
		font-weight: 600;
		font-variant-numeric: tabular-nums;
		pointer-events: none;
	}
	input:checked + span {
		border-color: var(--sui-brand-action);
		background: var(--sui-brand-action);
		color: var(--sui-on-brand-action);
	}
	input:focus-visible + span {
		outline: var(--sui-focus-ring-width) solid var(--sui-focus);
		outline-offset: var(--sui-focus-ring-offset);
	}
	input:active:not(:checked) + span {
		background: var(--sui-interactive-pressed);
	}
	@media (hover: hover) {
		label:hover input:not(:checked, :active) + span {
			border-color: var(--sui-control-border-hover);
			background: var(--sui-interactive-hover);
		}
	}
	.ends {
		display: flex;
		justify-content: space-between;
		gap: var(--sui-space-4);
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-control);
		line-height: 1.25rem;
	}
	.ends > :last-child {
		text-align: end;
	}
</style>
