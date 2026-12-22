<script lang="ts">
	import { Button, FormError, Link, PageHeader } from '@smykla-skalski/sui';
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
		<p class="text-sm font-semibold text-link">
			{event.effective_on ?? 'Date unknown'} · {labels[event.kind]}
		</p>
		<h3 class="font-semibold">{event.name}</h3>
		<p class="whitespace-pre-wrap text-sm">{event.instructions}</p>
		{#if event.document_id !== null}
			<Link href={`/api/documents/${event.document_id}/download`}
				>{titles.get(event.document_id) ?? 'Document'} (#{event.document_id})</Link
			>
		{/if}
		<p class="text-xs text-secondary">
			Version {event.revision} · Recorded {new Date(event.recorded_at)
				.toISOString()
				.replace('T', ' ')
				.slice(0, 19)} UTC
		</p>
	</div>
{/snippet}

<section class="space-y-5">
	<PageHeader
		title="Treatment history"
		description="Add a new event for each change. Use corrections for mistakes."
		>{#snippet actions()}<Button
				onclick={() => (editing = 'new')}
				disabled={editing !== null}
				tone="signal">Add event</Button
			>{/snippet}</PageHeader
	>
	{#if editing === 'new'}
		<EventForm documents={data.documents} {close} />
	{/if}
	{#if error}<FormError message={error} />{/if}
	{#if data.events.length === 0}
		<p class="text-sm text-secondary">No treatment events recorded.</p>
	{:else}
		<div class="flex flex-wrap items-center justify-between gap-2">
			<h2 class="font-semibold">Timeline</h2>
			<Button
				disabled={editing !== null || (!selectedOnly && !selected.length)}
				onclick={() => (selectedOnly = !selectedOnly)}
			>
				{selectedOnly ? 'Show all' : `Show selected (${selected.length})`}
			</Button>
		</div>
		<ol class="space-y-3">
			{#each visible as event (event.id)}
				<li
					id={`event-${event.id}`}
					class="scroll-mt-16 space-y-3 rounded-md border border-line bg-surface p-4"
				>
					<div class="flex items-start gap-3">
						{#if !selectedOnly}
							<input
								type="checkbox"
								class="group-check mt-1 shrink-0"
								bind:group={selected}
								value={event.id}
								aria-label={`Select ${event.name}, ${labels[event.kind]}, ${event.effective_on ?? 'date unknown'}`}
							/>
						{/if}
						{@render details(event)}
					</div>
					<div class="flex flex-wrap gap-2">
						<Button disabled={editing !== null} onclick={() => (editing = event)}
							>Correct event</Button
						>
						{#if event.revision > 1}
							<Button aria-expanded={!!history[event.id]} onclick={() => toggleHistory(event.id)}
								>{history[event.id] ? 'Hide versions' : 'View versions'}</Button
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
							<ol class="space-y-3 border-l-2 border-line pl-3">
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
