<script lang="ts">
	import { onMount } from 'svelte';
	import {
		ActionMenu,
		Button,
		Disclosure,
		EmptyState,
		Pill,
		Section,
		toast
	} from '@smykla-skalski/sui';
	import { invalidateAll } from '$app/navigation';
	import { page } from '$app/state';
	import { formatDate } from '$lib/format';
	import { count, tr } from '$lib/i18n';
	import { currentOn, localDate, nextActions, planText, type Revision } from '$lib/supplements';
	import { dueLabel, nowQueue, overdue } from '$lib/testOrders';
	import type { Supplement } from '$lib/types';
	import Page from '$lib/ui/Page.svelte';
	import type { PageData } from './$types';
	import History from './History.svelte';
	import Review from './Review.svelte';
	import ScheduleForm from './ScheduleForm.svelte';
	import Today from './Today.svelte';

	type Edit = { item?: Supplement; action: Revision['action']; correction?: boolean };

	let { data }: { data: PageData } = $props();
	let edit = $state.raw<Edit | null>(page.url.searchParams.has('add') ? { action: 'start' } : null);
	let today = $state('');
	let target = $state('');

	onMount(() => {
		today = localDate();
		target = location.hash;
		const timer = setInterval(() => (today = localDate()), 30000);
		return () => clearInterval(timer);
	});

	const items = $derived(
		data.supplements.map((item) => {
			const latest = item.history.at(-1);
			const current = currentOn(item.history, today || localDate());
			const review = data.reviews.find(
				(order) =>
					order.supplement_id === item.id && order.supplement_revision === current?.revision
			);
			const ended = current && !current.plan ? current : undefined;
			return { item, latest, current, review, ended };
		})
	);
	const active = $derived(items.filter(({ ended }) => !ended));
	const ended = $derived(items.filter(({ ended: entry }) => entry));

	async function saved() {
		const title = tr('Zapisano', 'Saved');
		try {
			await invalidateAll();
			toast({ title });
		} catch {
			toast({
				title,
				description: tr('Odśwież stronę, aby zobaczyć zmianę', 'Refresh to see the new schedule')
			});
		}
	}

	function verb(action: Revision['action']) {
		const names: Record<Revision['action'], string> = {
			start: tr('Ustaw plan', 'Add schedule'),
			change: tr('Zmień plan', 'Change schedule'),
			pause: tr('Zrób przerwę', 'Pause'),
			resume: tr('Wznów', 'Resume'),
			stop: tr('Odstaw', 'Stop'),
			restart: tr('Zacznij ponownie', 'Restart')
		};
		return names[action];
	}

	function choices(item: Supplement, latest?: Revision) {
		const steps = nextActions(latest).map((action) => ({
			label: verb(action),
			onselect: () => {
				edit = { item, action };
			}
		}));
		if (!latest) return steps;
		return [
			...steps,
			{ separator: true as const },
			{
				label: tr('Popraw ostatni wpis', 'Correct the latest entry'),
				onselect: () => {
					edit = { item, action: latest.action, correction: true };
				}
			}
		];
	}

	/** Says what the latest entry changes when it is still ahead. */
	function ahead(latest: Revision | undefined, current: Revision | undefined) {
		if (!latest || latest === current) return '';
		const date = formatDate(latest.effective_on);
		if (latest.plan) return tr(`Nowy plan od ${date}`, `New schedule from ${date}`);
		return latest.action === 'pause'
			? tr(`Przerwa od ${date}`, `Pause from ${date}`)
			: tr(`Odstawienie ${date}`, `Stops on ${date}`);
	}
</script>

{#snippet add()}
	<Button tone="signal" onclick={() => (edit = { action: 'start' })}
		>{tr('Dodaj suplement', 'Add supplement')}</Button
	>
{/snippet}

{#snippet product({ item, latest, current, review, ended: end }: (typeof items)[number])}
	{const next = $derived(ahead(latest, current))}
	<li id={`product-${item.id}`} class="product">
		<div class="head">
			<div class="min-w-0">
				<h3 class="font-semibold">{item.name}</h3>
				<p class="text-secondary">
					{#if end}
						{end.action === 'pause'
							? tr('Przerwa od', 'Paused since')
							: tr('Odstawiony', 'Stopped')}
						{formatDate(end.effective_on)}
					{:else if current?.plan}
						{planText(current.plan)}
					{:else}
						{[item.value, item.frequency].filter(Boolean).join(', ')}
					{/if}
				</p>
				{#if next}<p class="text-sm text-secondary">{next}</p>{/if}
				{#if item.notes}<p class="text-sm whitespace-pre-wrap text-secondary">{item.notes}</p>{/if}
			</div>
			{#if review?.status === 'requested' && nowQueue(review)}
				<Pill tone={overdue(review) ? 'danger' : 'warning'}
					>{tr('Ocena', 'Review')} · {dueLabel(review)}</Pill
				>
			{/if}
			<div class="act">
				<ActionMenu
					icon="more"
					align="end"
					label={`${tr('Opcje', 'Options')} · ${item.name}`}
					items={choices(item, latest)}
				/>
			</div>
		</div>
		{#if latest}
			<Disclosure
				summary={tr('Szczegóły i historia', 'Details and history')}
				hint={count(item.history.length, ['wpis', 'wpisy', 'wpisów'], ['entry', 'entries'])}
				open={target === `#product-${item.id}`}
			>
				<div class="details">
					{#if item.value || item.frequency}
						<p class="text-secondary">
							{tr('Zapis przed planem', 'Noted before the schedule')} · {[
								item.value,
								item.frequency
							]
								.filter(Boolean)
								.join(', ')}
						</p>
					{/if}
					{#if today && current?.plan}
						{#key [item.id, current.revision, review?.id, review?.revision, today].join('-')}
							<Review id={item.id} {today} {current} {review} evidence={data.evidence} />
						{/key}
					{/if}
					<section>
						<h4 class="mb-2 font-semibold">{tr('Historia zmian', 'History')}</h4>
						<History history={item.history} evidence={data.evidence} mounted={!!today} />
					</section>
				</div>
			</Disclosure>
		{/if}
	</li>
{/snippet}

<Page title={tr('Suplementy', 'Supplements')} actions={add}>
	{#if !items.length}
		<EmptyState
			title={tr('Nie ma jeszcze suplementów', 'No supplements yet')}
			description={tr(
				'Dodaj to, co przyjmujesz, a plan na dziś pojawi się na górze',
				'Add what you take and today’s schedule shows at the top'
			)}
			action={add}
		/>
	{:else}
		{#if today && data.supplements.some(({ history }) => history.length)}
			{#key data.supplements}<Today {today} />{/key}
		{/if}
		{#if active.length}
			<Section title={tr('Przyjmowane', 'Taking now')} count={active.length}>
				<ul role="list">
					{#each active as entry (entry.item.id)}{@render product(entry)}{/each}
				</ul>
			</Section>
		{/if}
		{#if ended.length}
			<Section title={tr('Wstrzymane i odstawione', 'Paused and stopped')} count={ended.length}>
				<ul role="list">
					{#each ended as entry (entry.item.id)}{@render product(entry)}{/each}
				</ul>
			</Section>
		{/if}
	{/if}
</Page>

{#key edit}
	{#if edit}
		<ScheduleForm
			item={edit.item}
			action={edit.action}
			correction={edit.correction}
			evidence={data.evidence}
			{saved}
		/>
	{/if}
{/key}

<style>
	.product {
		scroll-margin-block-start: 4rem;
		padding-block: var(--sui-space-3);
	}
	.product + :global(.product) {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	.head {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto auto;
		align-items: start;
		gap: var(--sui-space-2) var(--sui-space-4);
	}
	.act {
		grid-column: 3;
	}
	.details {
		display: grid;
		gap: var(--sui-space-5);
		font-size: var(--sui-font-size-control);
	}
</style>
