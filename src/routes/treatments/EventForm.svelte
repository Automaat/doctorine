<script lang="ts">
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
	class="grid gap-4 rounded-md border border-surface-200 bg-white p-4 sm:grid-cols-2"
	onsubmit={save}
>
	<h2 class="font-semibold sm:col-span-2">
		{original ? `Correct version ${original.revision}` : 'New event'}
	</h2>
	<label class="label">
		<span>Treatment name</span>
		<input class="input" name="name" value={original?.name ?? ''} required maxlength="200" />
	</label>
	<label class="label">
		<span>Event type</span>
		<select class="select" name="kind" value={original?.kind ?? 'start'}>
			<option value="start">Start</option>
			<option value="change">Change</option>
			<option value="stop">Stop</option>
		</select>
	</label>
	<div class="space-y-2">
		<label class="label">
			<span>Effective date</span>
			<input
				class="input"
				type="date"
				name="effective_on"
				value={original?.effective_on ?? ''}
				required={!unknownDate}
				disabled={unknownDate}
			/>
		</label>
		<label class="flex items-center gap-2 text-sm">
			<input type="checkbox" class="checkbox" bind:checked={unknownDate} /> Date unknown
		</label>
	</div>
	<label class="label">
		<span>Linked document (optional)</span>
		<select class="select" name="document_id" value={original?.document_id ?? ''}>
			<option value="">None</option>
			{#each documents as document}
				<option value={document.id}>{document.title} (#{document.id})</option>
			{/each}
		</select>
	</label>
	<label class="label sm:col-span-2">
		<span>Recorded instructions</span>
		<textarea
			class="textarea"
			name="instructions"
			value={original?.instructions ?? ''}
			required
			maxlength="4000"
			rows="3"></textarea>
	</label>
	<div class="flex flex-wrap items-center gap-3 sm:col-span-2">
		<button class="btn preset-filled-primary-500" type="submit" disabled={saving}
			>{original ? 'Save correction' : 'Save event'}</button
		>
		<button class="btn preset-tonal-surface" type="button" disabled={saving} onclick={() => close()}
			>Cancel</button
		>
		{#if error}<p class="text-sm text-error-700" role="alert">{error}</p>{/if}
	</div>
</form>
