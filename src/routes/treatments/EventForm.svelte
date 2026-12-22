<script lang="ts">
	import { Button, TextInput, Checkbox, FormError, Textarea } from '@smykla-skalski/sui';
	import { untrack } from 'svelte';
	import { api, ApiError } from '$lib/apiClient';
	import type { TreatmentEvent } from '$lib/types';

	let {
		original,
		documents,
		close
	}: {
		original?: TreatmentEvent;
		documents: { id: number; title: string }[];
		close: (saved?: TreatmentEvent) => void;
	} = $props();

	let unknownDate = $state(untrack(() => original?.effective_on === null));
	let error = $state('');
	let saving = $state(false);

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (saving) return;
		const form = new FormData(event.currentTarget as HTMLFormElement);
		saving = true;
		error = '';
		try {
			const path = original
				? `/api/treatment-events/${original.id}/corrections`
				: '/api/treatment-events';
			const saved = await api.post<TreatmentEvent>(path, {
				revision: original?.revision,
				name: form.get('name'),
				kind: form.get('kind'),
				effective_on: unknownDate ? null : form.get('effective_on'),
				instructions: form.get('instructions'),
				document_id: form.get('document_id') ? Number(form.get('document_id')) : null
			});
			close(saved);
		} catch (err) {
			error =
				err instanceof ApiError
					? err.message
					: 'Could not save event. Check the timeline before retrying.';
		} finally {
			saving = false;
		}
	}
</script>

<form
	class="grid gap-4 rounded-md border border-line bg-surface p-4 sm:grid-cols-2"
	onsubmit={save}
>
	<h2 class="font-semibold sm:col-span-2">
		{original ? `Correct version ${original.revision}` : 'New event'}
	</h2>
	<label class="field-label">
		<span>Treatment name</span>
		<TextInput name="name" value={original?.name ?? ''} required maxlength={200} />
	</label>
	<label class="field-label">
		<span>Event type</span>
		<select class="native-field" name="kind" value={original?.kind ?? 'start'}>
			<option value="start">Start</option>
			<option value="change">Change</option>
			<option value="stop">Stop</option>
		</select>
	</label>
	<div class="space-y-2">
		<label class="field-label">
			<span>Effective date</span>
			<input
				class="native-field"
				type="date"
				name="effective_on"
				value={original?.effective_on ?? ''}
				required={!unknownDate}
				disabled={unknownDate}
			/>
		</label>
		<Checkbox bind:checked={unknownDate}>Date unknown</Checkbox>
	</div>
	<label class="field-label">
		<span>Linked document (optional)</span>
		<select class="native-field" name="document_id" value={original?.document_id ?? ''}>
			<option value="">None</option>
			{#each documents as document}
				<option value={document.id}>{document.title} (#{document.id})</option>
			{/each}
		</select>
	</label>
	<label class="field-label sm:col-span-2">
		<span>Recorded instructions</span>
		<Textarea
			name="instructions"
			value={original?.instructions ?? ''}
			required
			maxlength={4000}
			rows={3}
		/>
	</label>
	<div class="flex flex-wrap items-center gap-3 sm:col-span-2">
		<Button type="submit" disabled={saving} tone="signal"
			>{original ? 'Save correction' : 'Save event'}</Button
		>
		<Button type="button" disabled={saving} onclick={() => close()}>Cancel</Button>
		{#if error}<FormError message={error} />{/if}
	</div>
</form>
