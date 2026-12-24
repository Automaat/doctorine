<script lang="ts">
	import { Checkbox, Disclosure, Field, SegmentedControl, Textarea } from '@smykla-skalski/sui';
	import { untrack } from 'svelte';
	import { api, ApiError } from '$lib/apiClient';
	import { tr } from '$lib/i18n';
	import type { TreatmentEvent } from '$lib/types';
	import FormModal from '$lib/ui/FormModal.svelte';
	import { kindName } from './events';

	let {
		original,
		documents,
		saved
	}: {
		original?: TreatmentEvent;
		documents: { id: number; title: string }[];
		/** Runs once the server has stored the event. */
		saved: (event: TreatmentEvent) => void | Promise<void>;
	} = $props();

	let open = $state(true);
	let kind = $state<string | null>(untrack(() => original?.kind ?? 'start'));
	let unknownDate = $state(untrack(() => original?.effective_on === null));

	async function save(form: FormData) {
		const path = original
			? `/api/treatment-events/${original.id}/corrections`
			: '/api/treatment-events';
		let stored: TreatmentEvent;
		try {
			stored = await api.post<TreatmentEvent>(path, {
				revision: original?.revision,
				name: form.get('name'),
				kind,
				effective_on: unknownDate ? null : form.get('effective_on'),
				instructions: form.get('instructions'),
				document_id: form.get('document_id') ? Number(form.get('document_id')) : null
			});
		} catch (error) {
			if (error instanceof ApiError) throw error;
			throw new Error(
				tr(
					'Nie udało się zapisać. Sprawdź listę, zanim spróbujesz ponownie',
					'Could not save event. Check the timeline before retrying.'
				),
				{ cause: error }
			);
		}
		void saved(stored);
	}
</script>

<FormModal
	bind:open
	title={original ? tr('Popraw wpis', 'Correct event') : tr('Nowy wpis', 'New event')}
	description={original
		? tr('Poprzednia wersja zostaje w historii', 'The previous version stays in the history')
		: tr(
				'Każda zmiana leczenia to nowy wpis. Pomyłkę popraw w istniejącym wpisie.',
				'Add a new event for each change. Use corrections for mistakes.'
			)}
	submitLabel={original
		? tr('Zapisz poprawkę', 'Save correction')
		: tr('Zapisz wpis', 'Save event')}
	{save}
>
	<Field
		label={tr('Nazwa leku lub leczenia', 'Treatment name')}
		name="name"
		value={original?.name ?? ''}
		maxlength={200}
		autocomplete="off"
		required
	/>
	<SegmentedControl
		label={tr('Co się stało', 'Event type')}
		bind:value={kind}
		options={(['start', 'change', 'stop'] as const).map((value) => ({
			value,
			label: kindName(value)
		}))}
	/>
	<div class="grid gap-2">
		<label class="field-label">
			<span>{tr('Od kiedy', 'Effective date')}</span>
			<input
				class="native-field"
				type="date"
				name="effective_on"
				value={original?.effective_on ?? ''}
				required={!unknownDate}
				disabled={unknownDate}
			/>
		</label>
		<Checkbox bind:checked={unknownDate} label={tr('Nie znam daty', 'Date unknown')} />
	</div>
	<label class="field-label">
		<span>{tr('Zalecenia', 'Recorded instructions')}</span>
		<Textarea
			name="instructions"
			value={original?.instructions ?? ''}
			placeholder={tr('np. 1 tabletka rano, na czczo', 'e.g. 1 tablet in the morning')}
			required
			maxlength={4000}
			rows={3}
		/>
	</label>
	{#if documents.length}
		<Disclosure
			summary={tr('Dokument', 'Document')}
			hint={tr('opcjonalnie', 'optional')}
			open={untrack(() => !!original?.document_id)}
		>
			<label class="field-label">
				<span>{tr('Powiązany dokument', 'Linked document')}</span>
				<select class="native-field" name="document_id" value={original?.document_id ?? ''}>
					<option value="">{tr('Bez dokumentu', 'None')}</option>
					{#each documents as document (document.id)}
						<option value={document.id}>{document.title}</option>
					{/each}
				</select>
			</label>
		</Disclosure>
	{/if}
</FormModal>
