<script lang="ts">
	import { ActionMenu, Button, Callout, Link, Section } from '@smykla-skalski/sui';
	import { goto } from '$app/navigation';
	import FollowUps from '$lib/FollowUps.svelte';
	import { formatDate } from '$lib/format';
	import { count, localeTag, tr } from '$lib/i18n';
	import { buildMarkers, outOfRange } from '$lib/markers';
	import MarkerRow from '$lib/ui/MarkerRow.svelte';
	import Page from '$lib/ui/Page.svelte';
	import type { PageData } from './$types';
	import Vitals from './Vitals.svelte';

	const visibleMarkers = 6;

	let { data }: { data: PageData } = $props();
	const markers = $derived(buildMarkers(data.examinations));
	const flagged = $derived(outOfRange(markers));
	const names = $derived(Object.fromEntries(markers.map(({ key, name }) => [key, name])));
	const latestExam = $derived(
		data.examinations
			.map(({ exam_date }) => exam_date)
			.sort()
			.at(-1)
	);
	const heading = $derived(
		new Intl.DateTimeFormat(localeTag(), {
			weekday: 'long',
			day: 'numeric',
			month: 'long',
			timeZone: 'UTC'
		}).format(new Date(`${data.clock.today}T00:00:00Z`))
	);
</script>

<Page title={tr('Dziś', 'Today')} description={heading}>
	{#snippet actions()}
		<ActionMenu
			tone="signal"
			align="end"
			items={[
				{
					label: tr('Wpis w dzienniku', 'Journal entry'),
					icon: 'editor',
					onselect: () => goto('/journal')
				},
				{
					label: tr('Masa ciała', 'Weight'),
					icon: 'gauge',
					onselect: () => goto('/weights?add')
				},
				{
					label: tr('Ciśnienie', 'Blood pressure'),
					icon: 'gauge',
					onselect: () => goto('/blood-pressure?add')
				},
				{ separator: true },
				{
					label: tr('Dokument lub wyniki PDF', 'Document or lab PDF'),
					icon: 'file',
					onselect: () => goto('/documents?add')
				},
				{
					label: tr('Badanie ręcznie', 'Exam by hand'),
					icon: 'file-valid',
					onselect: () => goto('/examinations?add')
				}
			]}>{tr('Dodaj', 'Add')}</ActionMenu
		>
	{/snippet}

	{#if data.logged === false}
		<div class="mb-8">
			<Callout title={tr('Jak się dziś czujesz?', 'How do you feel today?')}>
				{tr(
					'Oceń energię, senność i nastrój. To zajmie kilka sekund',
					'Rate your energy, sleepiness and mood. It takes a few seconds'
				)}
				{#snippet actions()}<Button href="/journal">{tr('Oceń', 'Check in')}</Button>{/snippet}
			</Callout>
		</div>
	{/if}

	<Vitals days={data.days} daily={data.daily} health={data.health} clock={data.clock} />

	<Section
		title={tr('Wyniki poza normą', 'Results out of range')}
		count={flagged.length || undefined}
		description={latestExam
			? `${tr('Liczy się najnowsza wartość każdego wskaźnika. Ostatnie badanie', 'Only the newest value of each marker counts. Latest exam')} ${formatDate(latestExam)}`
			: undefined}
	>
		{#if !markers.length}
			<p class="text-secondary">
				{tr('Nie ma jeszcze wyników badań.', 'No lab results yet.')}
				<Link href="/documents?add">{tr('Dodaj wyniki z PDF', 'Add results from a PDF')}</Link>
			</p>
		{:else if !flagged.length}
			<p class="text-secondary">
				{tr(
					'Wszystkie najnowsze wyniki mieszczą się w normie.',
					'All your latest results are in range.'
				)}
				<Link href="/results">{tr('Zobacz wszystkie', 'See all')}</Link>
			</p>
		{:else}
			<ul class="marker-list" role="list">
				{#each flagged.slice(0, visibleMarkers) as marker (marker.key)}<MarkerRow {marker} />{/each}
			</ul>
			<p class="mt-3">
				<Link href="/results"
					>{tr('Zobacz wszystkie', 'See all')}
					{count(
						markers.length,
						['wskaźnik', 'wskaźniki', 'wskaźników'],
						['marker', 'markers']
					)}</Link
				>
			</p>
		{/if}
	</Section>

	<FollowUps orders={data.testOrders} {names} />
</Page>
