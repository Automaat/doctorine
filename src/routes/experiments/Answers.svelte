<script lang="ts">
	const uid = $props.id();

	let {
		legend,
		hint,
		name,
		options,
		checked,
		ends
	}: {
		legend: string;
		hint?: string;
		name: string;
		options: { value: string; label: string }[];
		/** The answer already saved, if any. */
		checked?: string;
		/** What the first and last answers mean. */
		ends?: [string, string];
	} = $props();
</script>

<!--
@component
A required question answered with one tap on a large button.
-->
<fieldset aria-describedby={hint ? `${uid}-hint` : undefined}>
	<legend>{legend}</legend>
	{#if hint}<p id={`${uid}-hint`} class="hint">{hint}</p>{/if}
	<div class={['answers', { scale: options.length > 5 }]}>
		{#each options as { value, label } (value)}
			<label>
				<input type="radio" {name} {value} checked={checked === value} required />
				<span>{label}</span>
			</label>
		{/each}
	</div>
	{#if ends}
		<div class="ends" aria-hidden="true"><span>{ends[0]}</span><span>{ends[1]}</span></div>
	{/if}
</fieldset>

<style>
	fieldset {
		min-inline-size: 0;
		max-inline-size: 42rem;
	}
	legend {
		font-weight: 600;
	}
	.hint,
	.ends {
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-meta);
	}
	.answers {
		display: grid;
		grid-auto-flow: column;
		grid-auto-columns: minmax(0, 10rem);
		gap: var(--sui-space-2);
		margin-block-start: var(--sui-space-2);
	}
	.scale {
		grid-auto-flow: row;
		grid-template-columns: repeat(10, minmax(0, 1fr));
	}
	.ends {
		display: flex;
		justify-content: space-between;
		margin-block-start: var(--sui-space-1);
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
	@media (hover: hover) {
		input:hover:not(:checked) + span {
			border-color: var(--sui-control-border-hover);
		}
	}
	input:active:not(:checked) + span {
		background: var(--sui-interactive-pressed);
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
	@media (max-width: 40rem) {
		.scale {
			grid-template-columns: repeat(5, minmax(0, 1fr));
		}
		.scale label > span {
			min-block-size: 3.5rem;
		}
	}
</style>
