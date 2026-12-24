<script lang="ts">
	import { Button, Callout, ConfirmDialog, Link, Pill, Section, toast } from '@smykla-skalski/sui';
	import { page } from '$app/state';
	import { api, ApiError } from '$lib/apiClient';
	import {
		decisions,
		experimentDays,
		groupName,
		habits,
		phase,
		type Experiment
	} from '$lib/experiments';
	import { formatDate, formatRange } from '$lib/format';
	import { tr } from '$lib/i18n';
	import Page from '$lib/ui/Page.svelte';
	import CheckIn from './CheckIn.svelte';
	import Decide from './Decide.svelte';
	import Progress from './Progress.svelte';
	import Results from './Results.svelte';
	import Setup from './Setup.svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
	let experiments = $derived(data.experiments);
	let selected = $state<number | null>(null);
	const activeId = $derived(selected ?? Number(page.url.searchParams.get('id')));
	const current = $derived(experiments.find((x) => x.id === activeId) ?? experiments[0]);
	const others = $derived(experiments.filter((x) => x.id !== current?.id));
	let creating = $state(page.url.searchParams.has('add'));
	let saving = $state(false);
	let stopping = $state(false);

	const standing = $derived(current && phase(current));
	const todayGroup = $derived(
		current && experimentDays(current.plan).find(({ date }) => date === current.today)?.group
	);

	/** Shows the new view from its top, where the button that opened it no longer stands. */
	function show(form: boolean) {
		creating = form;
		document.getElementById('content')?.focus({ preventScroll: true });
		document.scrollingElement?.scrollTo?.(0, 0);
	}

	async function save(payload: object, success: string, experiment?: Experiment) {
		if (saving) return;
		saving = true;
		try {
			const result = await api.post<Experiment>(
				experiment ? '/api/experiments/' + experiment.id : '/api/experiments',
				experiment ? { ...payload, version: experiment.version } : payload
			);
			experiments = [result, ...experiments.filter((x) => x.id !== result.id)].sort(
				(a, b) => b.id - a.id
			);
			selected = result.id;
			if (!experiment) show(false);
			toast({ title: success });
		} catch (error) {
			if (error instanceof ApiError) throw error;
			throw new Error(
				tr('Nie udało się zapisać. Sprawdź połączenie.', 'Unable to save. Check your connection.'),
				{ cause: error }
			);
		} finally {
			saving = false;
		}
	}
</script>

<Page
	title={tr('Nawyki', 'Habit experiments')}
	description={current && !creating
		? habits()[current.plan.habit]
		: tr(
				'Przez 4 tygodnie porównujesz zwykły dzień z jedną zmianą',
				'For 4 weeks you compare your usual day with one change'
			)}
>
	{#snippet actions()}
		{#if current && !creating}
			<Button
				tone={experiments.every((x) => phase(x) === 'decided') ? 'signal' : 'default'}
				disabled={saving}
				onclick={() => show(true)}>{tr('Nowy eksperyment', 'New experiment')}</Button
			>
		{/if}
	{/snippet}

	{#if creating || !current}
		{#if !current}
			<ol class="steps" role="list">
				<li>
					<strong>{tr('Wybierasz jedną małą zmianę', 'You choose one small change')}</strong>
					{tr('Na przykład spacer po obiedzie', 'Such as a walk after lunch')}
				</li>
				<li>
					<strong
						>{tr('Co dzień oceniasz dzień od 1 do 10', 'You rate each day from 1 to 10')}</strong
					>
					{tr(
						'Dwa tygodnie są jak zwykle, dwa ze zmianą. Kolejność losujemy',
						'Two weeks are as usual and two have the change. We draw the order'
					)}
				</li>
				<li>
					<strong>{tr('Widzisz różnicę i decydujesz', 'You see the difference and decide')}</strong>
					{tr('Nawyk zostaje albo nie', 'The habit stays or goes')}
				</li>
			</ol>
		{/if}
		<Setup
			{saving}
			start={(plan) => save(plan, tr('Eksperyment rozpoczęty', 'Experiment started'))}
			cancel={current ? () => show(false) : undefined}
		/>
	{:else}
		{#if standing === 'running' && todayGroup}
			<div>
				<Callout title={`${tr('Dziś', 'Today')}: ${groupName(todayGroup)}`}>
					{todayGroup === 'A'
						? tr('Bez nowego nawyku, wszystko jak zawsze', 'No new habit, everything as always')
						: habits()[current.plan.habit]}
				</Callout>
			</div>
		{:else if standing === 'decided' && current.decision}
			<div>
				<Callout
					title={`${tr('Twoja decyzja', 'Your decision')}: ${decisions()[current.decision].label}`}
				>
					{decisions()[current.decision].description}
				</Callout>
			</div>
		{/if}
		{#if standing === 'running'}
			{@render checkIn(current)}
		{:else}
			<Results experiment={current} />
			{#if standing === 'deciding'}
				{#key current.id}
					<Decide
						{saving}
						decide={(decision) =>
							save({ decision }, tr('Decyzja zapisana', 'Decision saved'), current)}
					/>
				{/key}
			{/if}
		{/if}
		<Progress experiment={current}>
			{#if standing === 'running'}
				<div class="-ms-3 mt-2">
					<Button tone="ghost" disabled={saving} onclick={() => (stopping = true)}
						>{tr('Zakończ wcześniej', 'Stop early')}</Button
					>
				</div>
			{/if}
		</Progress>
		{#if standing === 'running'}
			<Results experiment={current} />
		{:else if standing === 'deciding' && !current.stopped_on}
			{@render checkIn(current)}
		{/if}
		{#if others.length}
			<Section title={tr('Inne eksperymenty', 'Other experiments')}>
				<ul class="others" role="list">
					{#each others as item (item.id)}
						<li>
							<div>
								<Link href={`/experiments?id=${item.id}`} onclick={() => (selected = null)}
									>{habits()[item.plan.habit]}</Link
								>
								<p>{formatRange(item.plan.start_on, item.stopped_on || item.end_on)}</p>
							</div>
							<Pill tone={phase(item) === 'deciding' ? 'info' : 'neutral'}
								>{item.decision
									? decisions()[item.decision].label
									: phase(item) === 'running'
										? tr('Trwa', 'Running')
										: tr('Czas na decyzję', 'Time to decide')}</Pill
							>
						</li>
					{/each}
				</ul>
			</Section>
		{/if}
	{/if}
</Page>

{#snippet checkIn(experiment: Experiment)}
	{#key experiment.id}
		<CheckIn
			{experiment}
			{saving}
			save={(change) => save(change, tr('Wpis zapisany', 'Check-in saved'), experiment)}
		/>
	{/key}
{/snippet}

{#if current}
	<ConfirmDialog
		bind:open={stopping}
		title={tr('Zakończyć eksperyment?', 'Stop this experiment?')}
		consequence={tr(
			'Wpisy zostaną, ale zamkną się i nie będzie wniosku. Tego nie da się cofnąć',
			'Your entries stay but lock, and there will be no conclusion. This cannot be undone'
		)}
		confirmLabel={tr('Zakończ eksperyment', 'Stop experiment')}
		failedLabel={(reason) => (reason instanceof Error ? reason.message : String(reason))}
		tone="stop"
		onconfirm={() =>
			save({ stop: true }, tr('Eksperyment zakończony', 'Experiment stopped'), current)}
	/>
{/if}

<style>
	.steps {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 15rem), 1fr));
		gap: var(--sui-space-4) var(--sui-space-6);
		margin-block-end: var(--sui-rhythm-section-gap);
		counter-reset: step;
	}
	.steps li {
		position: relative;
		padding-inline-start: 2.5rem;
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-meta);
		counter-increment: step;
	}
	.steps li::before {
		content: counter(step);
		position: absolute;
		inset: 0 auto auto 0;
		display: grid;
		place-items: center;
		inline-size: 1.75rem;
		block-size: 1.75rem;
		border-radius: 999px;
		background: var(--sui-brand-action-tint);
		color: var(--sui-brand-action-text);
		font-weight: 700;
	}
	.steps strong {
		display: block;
		color: var(--sui-text-primary);
	}
	.others li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: var(--sui-space-1) var(--sui-space-4);
		padding-block: var(--sui-space-2);
	}
	.others li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	.others p {
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-meta);
	}
</style>
