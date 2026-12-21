<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { api } from '$lib/apiClient';
	import type { TreatmentEvent } from '$lib/types';
	import EventForm from './EventForm.svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
	let editing = $state<TreatmentEvent | 'new' | null>(null);
	let selected = $state<number[]>([]);
	let selectedOnly = $state(false);
	let error = $state('');
	let history = $state<Record<number, Promise<TreatmentEvent[]> | undefined>>({});
	const visible = $derived(
		selectedOnly ? data.events.filter((e) => selected.includes(e.id)) : data.events
	);
	const titles = $derived(new Map(data.documents.map((d) => [d.id, d.title])));
	const labels = { start: 'Start', change: 'Change', stop: 'Stop' };

	async function close(saved?: TreatmentEvent) {
		editing = null;
		if (!saved) return;
		error = '';
		history[saved.id] = undefined;
		selectedOnly = false;
		try {
			await invalidateAll();
		} catch {
			error = 'Event saved. Reload to see the updated timeline.';
		}
	}

	function toggleHistory(id: number) {
		history[id] = history[id]
			? undefined
			: api.get<TreatmentEvent[]>(`/api/treatment-events/${id}/revisions`);
	}
</script>

{#snippet details(event: TreatmentEvent)}
	<div class="min-w-0 space-y-1 wrap-anywhere">
		<p class="text-sm font-semibold text-primary-700">
			{event.effective_on ?? 'Date unknown'} · {labels[event.kind]}
		</p>
		<h3 class="font-semibold">{event.name}</h3>
		<p class="whitespace-pre-wrap text-sm">{event.instructions}</p>
		{#if event.document_id !== null}
			<a
				class="text-sm text-primary-700 underline"
				href={`/api/documents/${event.document_id}/download`}
				>{titles.get(event.document_id) ?? 'Document'} (#{event.document_id})</a
			>
		{/if}
		<p class="text-xs text-surface-600">
			Version {event.revision} · Recorded {new Date(event.recorded_at)
				.toISOString()
				.replace('T', ' ')
				.slice(0, 19)} UTC
		</p>
	</div>
{/snippet}

<section class="space-y-5">
	<div class="flex flex-wrap items-center justify-between gap-3">
		<div>
			<h1 class="page-title">Treatment history</h1>
			<p class="text-sm text-surface-700">
				Add a new event for each change. Use corrections for mistakes.
			</p>
		</div>
		<button
			class="btn preset-filled-primary-500"
			onclick={() => (editing = 'new')}
			disabled={editing !== null}>Add event</button
		>
	</div>
	{#if editing === 'new'}
		<EventForm documents={data.documents} {close} />
	{/if}
	{#if error}<p class="text-error-700" role="alert">{error}</p>{/if}
	{#if data.events.length === 0}
		<p class="text-sm text-surface-700">No treatment events recorded.</p>
	{:else}
		<div class="flex flex-wrap items-center justify-between gap-2">
			<h2 class="font-semibold">Timeline</h2>
			<button
				class="btn btn-sm preset-tonal-primary-500"
				disabled={editing !== null || (!selectedOnly && !selected.length)}
				onclick={() => (selectedOnly = !selectedOnly)}
			>
				{selectedOnly ? 'Show all' : `Show selected (${selected.length})`}
			</button>
		</div>
		<ol class="space-y-3">
			{#each visible as event (event.id)}
				<li
					id={`event-${event.id}`}
					class="scroll-mt-16 space-y-3 rounded-md border border-surface-200 bg-white p-4"
				>
					<div class="flex items-start gap-3">
						{#if !selectedOnly}
							<input
								type="checkbox"
								class="checkbox mt-1 shrink-0"
								bind:group={selected}
								value={event.id}
								aria-label={`Select ${event.name}, ${labels[event.kind]}, ${event.effective_on ?? 'date unknown'}`}
							/>
						{/if}
						{@render details(event)}
					</div>
					<div class="flex flex-wrap gap-2">
						<button
							class="btn btn-sm preset-tonal-primary-500"
							disabled={editing !== null}
							onclick={() => (editing = event)}>Correct event</button
						>
						{#if event.revision > 1}
							<button
								class="btn btn-sm preset-tonal-surface"
								aria-expanded={!!history[event.id]}
								onclick={() => toggleHistory(event.id)}
								>{history[event.id] ? 'Hide versions' : 'View versions'}</button
							>
						{/if}
					</div>
					{#if editing && editing !== 'new' && editing.id === event.id}
						<EventForm original={editing} documents={data.documents} {close} />
					{/if}
					{#if history[event.id]}
						{#await history[event.id]}
							<p>Loading versions…</p>
						{:then versions}
							<ol class="space-y-3 border-l-2 border-surface-200 pl-3">
								{#each versions ?? [] as version}
									<li>{@render details(version)}</li>
								{/each}
							</ol>
						{:catch}
							<p role="alert">Could not load versions.</p>
						{/await}
					{/if}
				</li>
			{/each}
		</ol>
	{/if}
</section>
