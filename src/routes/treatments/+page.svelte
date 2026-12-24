<script lang="ts">
	import { onMount } from 'svelte';
	import {
		ActionMenu,
		Button,
		Checkbox,
		Disclosure,
		EmptyState,
		ErrorState,
		Link,
		Pill,
		Section,
		toast
	} from '@smykla-skalski/sui';
	import { invalidateAll } from '$app/navigation';
	import { page } from '$app/state';
	import { api } from '$lib/apiClient';
	import { formatDate, formatDateTime } from '$lib/format';
	import { tr } from '$lib/i18n';
	import type { TreatmentEvent } from '$lib/types';
	import Page from '$lib/ui/Page.svelte';
	import type { PageData } from './$types';
	import EventForm from './EventForm.svelte';
	import { kindName, newestFirst } from './events';

	let { data }: { data: PageData } = $props();
	let editing = $state.raw<{ original?: TreatmentEvent } | null>(
		page.url.searchParams.has('add') ? {} : null
	);
	let selecting = $state(false);
	let selected = $state<number[]>([]);
	let selectedOnly = $state(false);
	let versions = $state<Record<number, Promise<TreatmentEvent[]> | undefined>>({});
	let mounted = $state(false);

	const events = $derived(newestFirst(data.events));
	const visible = $derived(
		selectedOnly ? events.filter(({ id }) => selected.includes(id)) : events
	);
	const titles = $derived(new Map(data.documents.map((d) => [d.id, d.title])));

	onMount(() => (mounted = true));

	const dateText = (event: TreatmentEvent) =>
		event.effective_on ? formatDate(event.effective_on) : tr('Bez daty', 'Date unknown');

	function showAll() {
		selecting = false;
		selectedOnly = false;
		selected = [];
	}

	async function saved(event: TreatmentEvent) {
		if (versions[event.id]) loadVersions(event.id);
		selectedOnly = false;
		const title = tr('Wpis zapisany', 'Event saved');
		try {
			await invalidateAll();
			toast({ title });
		} catch {
			toast({
				title,
				description: tr('Odśwież stronę, aby zobaczyć zmianę', 'Reload to see the updated timeline')
			});
		}
	}

	function loadVersions(id: number) {
		versions[id] = api.get<TreatmentEvent[]>(`/api/treatment-events/${id}/revisions`);
	}
</script>

{#snippet add()}
	<Button tone="signal" onclick={() => (editing = {})}>{tr('Dodaj wpis', 'Add event')}</Button>
{/snippet}

{#snippet attachment(event: TreatmentEvent)}
	{#if event.document_id !== null}
		<p class="text-sm">
			<Link href={`/api/documents/${event.document_id}/download`}
				>{titles.get(event.document_id) ?? tr('Dokument', 'Document')}</Link
			>
		</p>
	{/if}
{/snippet}

{#snippet recorded(event: TreatmentEvent)}
	{#if mounted}<p class="text-sm text-secondary">
			{tr('Zapisano', 'Recorded')}
			{formatDateTime(event.recorded_at)}
		</p>{/if}
{/snippet}

<Page title={tr('Historia leczenia', 'Treatment history')} actions={add}>
	{#if !events.length}
		<EmptyState
			title={tr('Nie ma jeszcze wpisów', 'No treatment events yet')}
			description={tr(
				'Zapisz rozpoczęcie, zmianę lub zakończenie leczenia, a powstanie z tego oś czasu',
				'Record when a treatment starts, changes or stops to build a timeline'
			)}
			action={add}
		/>
	{:else}
		<Section
			title={tr('Od najnowszych', 'Newest first')}
			count={events.length}
			actions={events.length > 1 ? tools : undefined}
		>
			<ol role="list" class="timeline">
				{#each visible as event (event.id)}
					<li id={`event-${event.id}`}>
						<div class="when">
							{#if selecting && !selectedOnly}
								<Checkbox
									bare
									checked={selected.includes(event.id)}
									onchange={({ currentTarget }) =>
										(selected = currentTarget.checked
											? [...selected, event.id]
											: selected.filter((id) => id !== event.id))}
									aria-label={`${tr('Wybierz', 'Select')} ${event.name}, ${kindName(event.kind)}, ${dateText(event)}`}
								/>
							{/if}
							<span>{dateText(event)}</span>
						</div>
						<div class="what">
							<div class="title">
								<h3>{event.name}</h3>
								<Pill>{kindName(event.kind)}</Pill>
							</div>
							<p class="max-w-prose whitespace-pre-wrap">{event.instructions}</p>
							{@render attachment(event)}
							{@render recorded(event)}
							{#if event.revision > 1}
								<Disclosure
									summary={tr('Poprzednie wersje', 'Earlier versions')}
									hint={String(event.revision - 1)}
									ontoggle={({ currentTarget }) => {
										if (currentTarget.open && !versions[event.id]) loadVersions(event.id);
									}}
								>
									{#await versions[event.id]}
										<p class="text-secondary">{tr('Wczytuję…', 'Loading versions…')}</p>
									{:then list}
										<ol role="list" class="versions">
											{#each (list ?? [])
												.filter(({ revision }) => revision < event.revision)
												.toReversed() as version (version.revision)}
												<li>
													<p>
														<strong>{version.name}</strong>, {kindName(version.kind).toLowerCase()}, {dateText(
															version
														)}
													</p>
													<p class="whitespace-pre-wrap">{version.instructions}</p>
													{@render attachment(version)}
													{@render recorded(version)}
												</li>
											{/each}
										</ol>
									{:catch}
										<ErrorState
											title={tr('Nie udało się wczytać wersji', 'Could not load versions')}
											description={tr(
												'Sprawdź połączenie i spróbuj ponownie',
												'Check your connection and try again'
											)}
											onretry={() => loadVersions(event.id)}
										/>
									{/await}
								</Disclosure>
							{/if}
						</div>
						<ActionMenu
							icon="more"
							align="end"
							label={`${tr('Opcje', 'Options')} · ${event.name}, ${dateText(event)}`}
							items={[
								{
									label: tr('Popraw wpis', 'Correct event'),
									icon: 'editor',
									onselect: () => (editing = { original: event })
								}
							]}
						/>
					</li>
				{/each}
			</ol>
		</Section>
	{/if}
</Page>

{#snippet tools()}
	{#if selectedOnly}
		<Button onclick={showAll}>{tr('Pokaż wszystkie', 'Show all')}</Button>
	{:else if selecting}
		<div class="flex flex-wrap justify-end gap-2">
			<Button tone="ghost" onclick={showAll}>{tr('Anuluj', 'Cancel')}</Button>
			<Button disabled={!selected.length} onclick={() => (selectedOnly = true)}
				>{tr('Pokaż wybrane', 'Show selected')} ({selected.length})</Button
			>
		</div>
	{:else}
		<Button onclick={() => (selecting = true)}>{tr('Wybierz wpisy', 'Select events')}</Button>
	{/if}
{/snippet}

{#key editing}
	{#if editing}
		<EventForm original={editing.original} documents={data.documents} {saved} />
	{/if}
{/key}

<style>
	.timeline > li {
		position: relative;
		display: grid;
		grid-template-columns: 9rem minmax(0, 1fr) auto;
		gap: var(--sui-space-1) var(--sui-space-8);
		padding-block-end: var(--sui-space-6);
		scroll-margin-block-start: 4rem;
	}
	.timeline > li::before {
		content: '';
		position: absolute;
		inset-inline-start: calc(9rem + var(--sui-space-8) / 2 - 1px);
		inset-block: 0.75rem -0.75rem;
		inline-size: 2px;
		background: var(--sui-border-divider);
	}
	.timeline > li:last-child::before {
		display: none;
	}
	.timeline > li::after {
		content: '';
		position: absolute;
		inset-inline-start: calc(9rem + var(--sui-space-8) / 2 - 0.3125rem);
		inset-block-start: 0.5rem;
		inline-size: 0.625rem;
		block-size: 0.625rem;
		border: 2px solid var(--sui-canvas);
		border-radius: 999px;
		background: var(--sui-chart-ink);
	}
	.timeline > li:target .title h3 {
		text-decoration: underline;
		text-decoration-color: var(--sui-link);
		text-decoration-thickness: 2px;
		text-underline-offset: 0.25em;
	}
	.when {
		display: flex;
		align-items: center;
		gap: var(--sui-space-2);
		block-size: 1.5rem;
		color: var(--sui-text-secondary);
		font-variant-numeric: tabular-nums;
	}
	.what {
		display: grid;
		align-content: start;
		gap: var(--sui-space-1);
	}
	.title {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--sui-space-1) var(--sui-space-2);
	}
	.title h3 {
		font-weight: 600;
	}
	.versions {
		display: grid;
		gap: var(--sui-space-4);
		font-size: var(--sui-font-size-control);
	}
	@media (max-width: 47.9375rem) {
		.timeline > li {
			grid-template-columns: minmax(0, 1fr) auto;
			column-gap: var(--sui-space-4);
			padding-inline-start: 1.5rem;
		}
		.timeline > li::before {
			inset-inline-start: calc(0.3125rem - 1px);
		}
		.timeline > li::after {
			inset-inline-start: 0;
		}
		.what {
			grid-area: 2 / 1 / auto / -1;
		}
	}
</style>
