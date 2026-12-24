<script lang="ts">
	import { onMount } from 'svelte';
	import { Button, IconButton, Popover, TextInput } from '@smykla-skalski/sui';
	import { tr } from '$lib/i18n';
	import type { ResultDefinition } from '$lib/types';
	import {
		applyDefinition,
		definitionHint,
		emptyDraft,
		matchingDefinitions,
		rename,
		unitOptions,
		type ResultDraft
	} from './drafts';

	const uid = $props.id();
	const closeAfter = 120;

	let {
		drafts = $bindable(),
		definitions
	}: { drafts: ResultDraft[]; definitions: ResultDefinition[] } = $props();

	let listing = $state<number | null>(null);
	let lit = $state(-1);
	const fields = $state<Record<number, HTMLInputElement | null>>({});
	let nextId = 1;
	const units = $derived(unitOptions(definitions));

	onMount(() => {
		drafts = [emptyDraft(nextId++)];
	});

	function add() {
		drafts.push(emptyDraft(nextId++));
	}

	function open(draft: ResultDraft) {
		listing = draft.id;
		lit = -1;
	}

	function choose(draft: ResultDraft, definition: ResultDefinition, event: Event) {
		event.preventDefault();
		applyDefinition(draft, definition);
		listing = null;
	}

	/** Waits, so a press on a suggestion lands before the list goes away. */
	function closeSoon() {
		setTimeout(() => (listing = null), closeAfter);
	}

	function onkeydown(draft: ResultDraft, event: KeyboardEvent) {
		if (listing !== draft.id) return;
		const matches = matchingDefinitions(definitions, draft.name);
		if (event.key === 'Escape') {
			event.preventDefault();
			event.stopPropagation();
			listing = null;
		} else if (event.key === 'Enter' && matches.length) {
			choose(draft, matches[Math.max(0, lit)], event);
		} else if ((event.key === 'ArrowDown' || event.key === 'ArrowUp') && matches.length) {
			event.preventDefault();
			const by = event.key === 'ArrowDown' ? 1 : -1;
			lit = lit < 0 && by < 0 ? matches.length - 1 : (lit + by + matches.length) % matches.length;
		}
	}
</script>

<!--
@component
The values of an exam typed by hand, one per row. A name offers the markers already saved, and
choosing one brings its unit and joins its history.
-->
<div class="rows">
	{#each drafts as draft, index (draft.id)}
		{const matches = $derived(matchingDefinitions(definitions, draft.name))}
		{const showing = $derived(listing === draft.id && matches.length > 0)}
		<div class={['row', { later: index > 0 }]}>
			<div class="field-label name">
				<label for={`${uid}-name-${draft.id}`}>{tr('Wskaźnik', 'Marker')}</label>
				<input
					bind:this={fields[draft.id]}
					id={`${uid}-name-${draft.id}`}
					value={draft.name}
					class="native-field"
					maxlength={200}
					placeholder={tr('Np. TSH', 'For example TSH')}
					autocomplete="off"
					role="combobox"
					aria-autocomplete="list"
					aria-expanded={showing}
					aria-controls={`${uid}-list-${draft.id}`}
					aria-activedescendant={showing && lit >= 0
						? `${uid}-option-${draft.id}-${lit}`
						: undefined}
					onfocus={() => open(draft)}
					onblur={closeSoon}
					onkeydown={(event) => onkeydown(draft, event)}
					oninput={(event) => {
						rename(draft, event.currentTarget.value, definitions);
						open(draft);
					}}
				/>
				<Popover anchor={fields[draft.id]} open={showing} dismiss="manual" width="min-trigger">
					<div
						id={`${uid}-list-${draft.id}`}
						class="list"
						role="listbox"
						aria-label={tr('Podpowiedzi', 'Suggestions')}
					>
						{#each matches as definition, at (definition.id)}
							<button
								id={`${uid}-option-${draft.id}-${at}`}
								type="button"
								tabindex="-1"
								class={['autocomplete-option', { lit: at === lit }]}
								role="option"
								aria-selected={definition.id === draft.definitionID}
								onmousedown={(event) => choose(draft, definition, event)}
							>
								<span class="autocomplete-option-title">{definition.name}</span>
								<span class="autocomplete-option-meta">{definitionHint(definition)}</span>
							</button>
						{/each}
					</div>
				</Popover>
			</div>
			<label class="field-label">
				<span>{tr('Wartość', 'Value')}</span>
				<TextInput
					bind:value={draft.value}
					maxlength={120}
					placeholder={tr('44 lub <5', '44 or <5')}
					autocomplete="off"
				/>
			</label>
			<label class="field-label">
				<span>{tr('Jednostka', 'Unit')}</span>
				<select bind:value={draft.unit} class="native-field">
					<option value="">{tr('Brak', 'None')}</option>
					{#each units as unit (unit)}<option value={unit}>{unit}</option>{/each}
				</select>
			</label>
			<div class="remove">
				<IconButton
					icon="trash"
					toolbar
					label={draft.name
						? tr(`Usuń ${draft.name}`, `Remove ${draft.name}`)
						: tr('Usuń ten wiersz', 'Remove this row')}
					onclick={() => (drafts = drafts.filter(({ id }) => id !== draft.id))}
				/>
			</div>
		</div>
	{/each}
	<div>
		<Button type="button" tone="add" onclick={add}>{tr('Dodaj wynik', 'Add result')}</Button>
	</div>
</div>

<style>
	.rows {
		display: grid;
		gap: var(--sui-space-3);
	}
	.row {
		display: grid;
		grid-template-columns: minmax(0, 1.6fr) minmax(0, 1fr) minmax(0, 1fr) auto;
		align-items: end;
		gap: var(--sui-space-3);
	}
	.list {
		max-block-size: 18rem;
		overflow-y: auto;
		padding: var(--sui-space-1);
	}
	.lit {
		outline: var(--sui-focus-ring-width) solid var(--sui-focus);
		outline-offset: var(--sui-focus-ring-inset);
	}
	@media (min-width: 48rem) {
		.later .field-label > :global(:is(span, label):first-child) {
			position: absolute;
			inline-size: 1px;
			block-size: 1px;
			overflow: hidden;
			clip-path: inset(50%);
			white-space: nowrap;
		}
	}
	@media (max-width: 47.9375rem) {
		.row {
			grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) auto;
		}
		.name {
			grid-column: 1 / -1;
		}
		.later {
			border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
			padding-block-start: var(--sui-space-3);
		}
	}
</style>
