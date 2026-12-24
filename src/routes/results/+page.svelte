<script lang="ts">
	import { Button, EmptyState, SearchField, Section, SegmentedControl } from '@smykla-skalski/sui';
	import { count, tr } from '$lib/i18n';
	import { buildMarkers, groupName, markerGroups, outOfRange } from '$lib/markers';
	import MarkerRow from '$lib/ui/MarkerRow.svelte';
	import Page from '$lib/ui/Page.svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
	let search = $state('');
	let scope = $state<string | null>('all');

	const markers = $derived(buildMarkers(data.examinations));
	const flagged = $derived(outOfRange(markers));
	const query = $derived(search.trim().toLocaleLowerCase('pl'));
	const shown = $derived(
		(scope === 'flagged' ? flagged : markers).filter(
			({ name, key }) =>
				!query || name.toLocaleLowerCase('pl').includes(query) || key.includes(query)
		)
	);
	const groups = $derived(
		markerGroups
			.map((group) => ({ group, items: shown.filter((marker) => marker.group === group) }))
			.filter(({ items }) => items.length)
	);
</script>

<Page
	title={tr('Wyniki badań', 'Lab results')}
	description={markers.length
		? `${count(markers.length, ['wskaźnik', 'wskaźniki', 'wskaźników'], ['marker', 'markers'])} ${tr('z', 'from')} ${count(data.examinations.length, ['badania', 'badań', 'badań'], ['exam', 'exams'])}`
		: undefined}
>
	{#snippet actions()}
		<Button href="/documents?add" tone="signal">{tr('Dodaj wyniki', 'Add results')}</Button>
	{/snippet}

	{#if !markers.length}
		<EmptyState
			title={tr('Nie ma jeszcze wyników', 'No results yet')}
			description={tr(
				'Dodaj PDF z laboratorium, a wartości i normy odczytamy na tym serwerze',
				'Add a lab PDF and its values and ranges are read on this server'
			)}
		>
			{#snippet action()}
				<Button href="/documents?add">{tr('Dodaj PDF', 'Add a PDF')}</Button>
			{/snippet}
		</EmptyState>
	{:else}
		<div class="mb-6 flex flex-wrap items-end gap-3">
			<div class="min-w-0 flex-1 basis-64">
				<SearchField
					label={tr('Szukaj wskaźnika', 'Find a marker')}
					bind:value={search}
					placeholder={tr('Np. ferrytyna', 'For example ferritin')}
				/>
			</div>
			<SegmentedControl
				label={tr('Pokaż', 'Show')}
				hideLabel
				bind:value={scope}
				options={[
					{ value: 'all', label: tr('Wszystkie', 'All'), count: markers.length },
					{ value: 'flagged', label: tr('Poza normą', 'Out of range'), count: flagged.length }
				]}
			/>
		</div>
		{#each groups as { group, items } (group)}
			<Section title={groupName(group)} count={items.length}>
				<ul class="marker-list" role="list">
					{#each items as marker (marker.key)}<MarkerRow {marker} />{/each}
				</ul>
			</Section>
		{:else}
			<EmptyState
				live
				title={tr('Nic nie pasuje', 'Nothing matches')}
				description={query
					? tr(
							'Sprawdź pisownię lub wyczyść wyszukiwanie',
							'Check the spelling or clear the search'
						)
					: tr('Najnowsze wyniki mieszczą się w normie', 'Your latest results are in range')}
				step={tr(
					'Wybierz „Wszystkie”, aby zobaczyć całą listę',
					'Choose “All” to see the whole list'
				)}
			/>
		{/each}
	{/if}
</Page>
