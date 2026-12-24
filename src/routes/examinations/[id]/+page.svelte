<script lang="ts">
	import {
		BackLink,
		Button,
		ConfirmDialog,
		Disclosure,
		FactList,
		Link,
		Pill,
		Section,
		toast
	} from '@smykla-skalski/sui';
	import { goto } from '$app/navigation';
	import { api } from '$lib/apiClient';
	import { formatDate } from '$lib/format';
	import { tr } from '$lib/i18n';
	import { groupName } from '$lib/markers';
	import Page from '$lib/ui/Page.svelte';
	import {
		categoryName,
		examName,
		flaggedText,
		ownTitle,
		readingOrder,
		resultCount,
		sources,
		statusName
	} from '../exam';
	import type { PageData } from './$types';
	import ResultRow from './ResultRow.svelte';

	let { data }: { data: PageData } = $props();
	let asking = $state(false);

	const exam = $derived(data.examination);
	const order = $derived(readingOrder(exam));
	const read = $derived(sources(exam));
	const facts = $derived(
		[
			{ label: tr('Nazwa', 'Title'), value: ownTitle(exam) ? null : exam.title },
			{ label: tr('Placówka', 'Facility'), value: exam.facility },
			{ label: tr('Rodzaj badania', 'Category'), value: categoryName(exam.category) },
			{
				label: tr('Ocena całego badania', 'Overall result'),
				value: statusName(exam.result_status)
			},
			{ label: tr('Podsumowanie', 'Summary'), value: exam.summary }
		].filter(({ value }) => value)
	);

	async function remove() {
		await api.del(`/api/examinations/${exam.id}`);
		toast({ title: tr('Badanie usunięte', 'Exam deleted') });
		await goto('/examinations');
	}
</script>

<Page
	title={examName(exam)}
	description={[
		ownTitle(exam) ? formatDate(exam.exam_date) : null,
		exam.results.length ? resultCount(exam.results.length) : null
	]
		.filter(Boolean)
		.join(' · ') || undefined}
>
	{#snippet kicker()}<BackLink
			href="/examinations"
			label={tr('Wszystkie badania', 'All exams')}
		/>{/snippet}
	{#snippet status()}{#if order.outside.length}<Pill tone="danger"
				>{flaggedText(order.outside.length)}</Pill
			>{/if}{/snippet}
	{#snippet actions()}
		<Button type="button" tone="stop-quiet" onclick={() => (asking = true)}
			>{tr('Usuń badanie', 'Delete exam')}</Button
		>
	{/snippet}

	{#if !exam.results.length}
		<p class="text-secondary">
			{tr('To badanie nie ma zapisanych wartości', 'This exam has no saved values')}
		</p>
	{/if}
	{#if order.outside.length}
		<Section title={tr('Poza normą', 'Out of range')} count={order.outside.length}>
			<ul class="marker-list" role="list">
				{#each order.outside as item (item.result.id)}<ResultRow {...item} />{/each}
			</ul>
		</Section>
	{/if}
	{#each order.groups as { group, items } (group)}
		<Section title={groupName(group)} count={items.length}>
			<ul class="marker-list" role="list">
				{#each items as item (item.result.id)}<ResultRow {...item} />{/each}
			</ul>
		</Section>
	{/each}

	{#if facts.length || exam.notes || read.length}
		<Section title={tr('O tym badaniu', 'About this exam')}>
			{#if facts.length}<FactList layout="rows" {facts} />{/if}
			{#if exam.notes}
				<p class="mt-4 max-w-prose whitespace-pre-wrap">{exam.notes}</p>
			{/if}
			{#if read.length}
				<div class="mt-4">
					<Disclosure
						summary={tr('Skąd są te wartości', 'Where these values come from')}
						hint="PDF"
					>
						<ul role="list" class="grid gap-3 text-sm">
							{#each read as source (`${source.documentId ?? source.digest}:${source.page}`)}
								<li>
									{#if source.documentId}
										<Link href={`/api/documents/${source.documentId}/download`}
											>{tr('Oryginalny PDF', 'Original PDF')}</Link
										>
									{:else}
										{tr('Usunięty PDF', 'Removed PDF')} {source.digest}
									{/if}
									· {tr('strona', 'page')}
									{source.page}
									<p class="text-secondary">{source.names.join(', ')}</p>
								</li>
							{/each}
						</ul>
					</Disclosure>
				</div>
			{/if}
		</Section>
	{/if}
</Page>

<ConfirmDialog
	bind:open={asking}
	title={tr('Usunąć to badanie?', 'Delete this exam?')}
	consequence={tr(
		`${examName(exam)}: zniknie razem z wynikami (${exam.results.length}). Tego nie da się cofnąć`,
		`${examName(exam)}: its results (${exam.results.length}) go too. This cannot be undone`
	)}
	confirmLabel={tr('Usuń badanie', 'Delete exam')}
	tone="stop"
	onconfirm={remove}
/>
