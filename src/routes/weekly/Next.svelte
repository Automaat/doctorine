<script lang="ts">
	import { Link, Pill, Section } from '@smykla-skalski/sui';
	import {
		dayNumber,
		decisions,
		experimentDays,
		groupName,
		habits,
		phase,
		type Experiment
	} from '$lib/experiments';
	import { formatRange } from '$lib/format';
	import { count, tr } from '$lib/i18n';
	import { dueLabel, nowQueue, overdue, requirementLabel } from '$lib/testOrders';
	import type { TestOrder } from '$lib/types';

	let {
		plan,
		experiments,
		from,
		to
	}: {
		plan: { orders: TestOrder[] | null; unverified: boolean };
		experiments: Experiment[] | null;
		/** The first and last day of the week shown. */
		from: string;
		to: string;
	} = $props();

	const waiting = $derived(
		(plan.orders ?? [])
			.filter(nowQueue)
			.sort((a, b) => (a.due_on ?? '9999').localeCompare(b.due_on ?? '9999'))
	);
	const later = $derived((plan.orders?.length ?? 0) - waiting.length);
	const shown = $derived(
		(experiments ?? []).filter(
			(item) => phase(item) !== 'decided' || (item.plan.start_on <= to && item.end_on >= from)
		)
	);

	function logged(item: Experiment) {
		const days = experimentDays(item.plan).filter(
			({ date }) =>
				date >= from &&
				date <= to &&
				date <= item.last_due &&
				(!item.stopped_on || date <= item.stopped_on)
		);
		return { done: days.filter(({ date }) => item.entries[date]).length, due: days.length };
	}

	function progress(item: Experiment) {
		if (phase(item) !== 'running')
			return formatRange(item.plan.start_on, item.stopped_on || item.end_on);
		return `${tr('Dzień', 'Day')} ${dayNumber(item)} ${tr('z', 'of')} 28 · ${tr('dziś', 'today')}: ${groupName(item.plan.order[Math.floor((dayNumber(item) - 1) / 7)])}`;
	}
</script>

<Section title={tr('Co dalej', 'What is next')}>
	{#if waiting.length || shown.length}
		<ul role="list">
			{#each waiting as order (order.id)}
				<li>
					<div class="copy">
						<Link href={`/#order-${order.id}`}
							>{order.reason || requirementLabel(order.requirements)}</Link
						>
						{#if order.candidates.length}
							<p>
								{tr('Są wyniki, które mogą pasować', 'Some results may match')}
							</p>
						{/if}
					</div>
					<Pill
						tone={overdue(order) ? 'danger' : order.due_on === order.today ? 'warning' : 'neutral'}
						>{dueLabel(order)}</Pill
					>
				</li>
			{/each}
			{#each shown as item (item.id)}
				{const entries = $derived(logged(item))}
				<li>
					<div class="copy">
						<Link href={`/experiments?id=${item.id}`}>{habits()[item.plan.habit]}</Link>
						<p>
							{progress(item)}
							{#if entries.due}
								· {tr('wpisy w tym tygodniu', 'entries this week')}
								{entries.done}
								{tr('z', 'of')}
								{entries.due}
							{/if}
						</p>
					</div>
					{#if item.decision}
						<Pill>{decisions()[item.decision].label}</Pill>
					{:else if phase(item) === 'deciding'}
						<Pill tone="info">{tr('Czas na decyzję', 'Time to decide')}</Pill>
					{:else}
						<Pill>{tr('Eksperyment trwa', 'Experiment running')}</Pill>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
	<div class="notes">
		{#if plan.unverified}
			<p>
				{tr(
					'Plan badań jest niedostępny dla tego konta',
					'The follow-up plan is not available for this account'
				)}
			</p>
		{:else if !plan.orders}
			<p>
				{tr(
					'Nie udało się wczytać planu badań. Spróbuj ponownie',
					'Could not load follow-ups. Please try again'
				)}
			</p>
		{:else if later}
			<p>
				{waiting.length
					? tr('Później', 'Later')
					: tr('Nic pilnego. W planie', 'Nothing due. Planned')}:
				{count(later, ['badanie', 'badania', 'badań'], ['follow-up', 'follow-ups'])}.
				<Link href="/#follow-ups">{tr('Zobacz plan', 'View plan')}</Link>
			</p>
		{:else if !waiting.length}
			<p>
				{tr('Żadne badanie nie czeka.', 'No open follow-ups.')}
				<Link href="/#follow-ups">{tr('Zobacz plan', 'View plan')}</Link>
			</p>
		{/if}
		{#if !experiments}
			<p>
				{tr('Nie udało się wczytać eksperymentów', 'Could not load experiments')}
			</p>
		{/if}
	</div>
</Section>

<style>
	li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: var(--sui-space-1) var(--sui-space-4);
		padding-block: var(--sui-space-3);
	}
	li:first-child {
		padding-block-start: 0;
	}
	li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	.copy {
		flex: 1 1 14rem;
		min-inline-size: 0;
	}
	.copy p,
	.notes {
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-meta);
	}
	ul + .notes:not(:empty) {
		margin-block-start: var(--sui-space-2);
	}
</style>
