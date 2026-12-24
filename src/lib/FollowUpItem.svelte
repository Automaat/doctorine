<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import {
		Button,
		Checkbox,
		ConfirmDialog,
		Disclosure,
		FactLine,
		Link,
		Pill
	} from '@smykla-skalski/sui';
	import { formatDate } from '$lib/format';
	import { count, tr } from '$lib/i18n';
	import PlanEditor from '$lib/PlanEditor.svelte';
	import ReviewEditor from '$lib/ReviewEditor.svelte';
	import {
		dueLabel,
		groupLabel,
		missing,
		overdue,
		requirementLabel,
		testName,
		type TestNames
	} from '$lib/testOrders';
	import type { TestOrder } from '$lib/types';

	let {
		order,
		busy,
		save,
		names = {},
		expanded = false
	}: {
		order: TestOrder;
		busy: boolean;
		save: (body: object) => Promise<void>;
		names?: TestNames;
		expanded?: boolean;
	} = $props();
	let selected = $state<number[]>([]);
	let open = $state(untrack(() => expanded));
	let canceling = $state(false);
	let remaining = $derived(missing(order, selected));
	const review = $derived(!!order.supplement_id);
	const title = $derived(order.reason || requirementLabel(order.requirements, names));
	const due = $derived(order.due_on === order.today);
	const urgent = $derived(due || overdue(order) || order.candidates.length > 0);
	const markers = $derived(
		count(order.requirements.length, ['wskaźnik', 'wskaźniki', 'wskaźników'], ['marker', 'markers'])
	);

	onMount(() => {
		if (location.hash === `#order-${order.id}`) open = true;
	});

	function toggle(id: number, chosen: boolean) {
		selected = chosen ? [...selected, id] : selected.filter((other) => other !== id);
	}
</script>

<li id={`order-${order.id}`} class="row">
	<Disclosure summary={title} hint={urgent ? markers : `${dueLabel(order)} · ${markers}`} bind:open>
		<div class="grid gap-4 text-sm">
			<FactLine class="text-secondary">
				<span>{tr('Od', 'Since')} {formatDate(order.requested_on)}</span>
				<span
					>{order.cadence_months
						? tr(`co ${order.cadence_months} mies.`, `every ${order.cadence_months} months`)
						: tr('jednorazowo', 'one-time')}</span
				>
				{#if order.date_source === 'Deferred'}<span>{tr('odłożone', 'deferred')}</span>{/if}
				{#if review}<span
						>{order.supplement_digest
							? tr('w przypomnieniu na Telegramie', 'in the Telegram reminder')
							: tr('bez przypomnienia na Telegramie', 'not in the Telegram reminder')}</span
					>{/if}
			</FactLine>
			{#if order.preparation}
				<div>
					<h4 class="mb-1 font-semibold">{tr('Jak się przygotować', 'Preparation')}</h4>
					<p class="max-w-prose whitespace-pre-wrap">{order.preparation}</p>
				</div>
			{/if}
			{#if order.candidates.length && !order.manual_only}
				<fieldset class="grid gap-2">
					<legend class="mb-1 font-semibold"
						>{tr('Wybierz pasujące wyniki', 'Choose matching results')}</legend
					>
					{#each order.candidates as candidate (candidate.id)}
						<div class="flex flex-wrap items-center gap-x-3 gap-y-1">
							<Checkbox
								label={`${formatDate(candidate.date)} · ${candidate.keys.map((key) => testName(key, names)).join(', ')}`}
								checked={selected.includes(candidate.id)}
								onchange={(event) => toggle(candidate.id, event.currentTarget.checked)}
							/>
							<Link href={`/examinations/${candidate.id}`}>{tr('Otwórz badanie', 'Open exam')}</Link
							>
						</div>
					{/each}
				</fieldset>
			{/if}
			{#if order.manual_only}
				<p>
					{tr('Wymaga ręcznego potwierdzenia', 'Needs manual confirmation')} · {requirementLabel(
						order.requirements,
						names
					)}
				</p>
			{:else if remaining.length}
				<div>
					<h4 class="mb-1 font-semibold">
						{order.candidates.length
							? tr('Brakuje w wyborze', 'Missing from the selection')
							: tr('Czeka na wyniki', 'Waiting for results')}
					</h4>
					<ul class="flex flex-wrap gap-1.5" role="list">
						{#each remaining as group (group.join('|'))}
							<li>
								<Pill>{groupLabel(group, names)}</Pill>
								<ConfirmDialog
									bind:open={canceling}
									title={review
										? tr('Odwołać tę ocenę?', 'Cancel this review?')
										: tr('Usunąć z planu?', 'Cancel this order?')}
									consequence={review
										? tr(
												'Dawkowanie suplementu pozostanie bez zmian',
												'The supplement schedule stays unchanged'
											)
										: tr('Kolejne powtórzenia też się nie pojawią', 'Future repeats stop as well')}
									confirmLabel={review
										? tr('Odwołaj ocenę', 'Cancel review')
										: tr('Usuń z planu', 'Cancel order')}
									cancelLabel={tr('Zostaw', 'Keep it')}
									tone="stop"
									onconfirm={() => save({ status: 'canceled' })}
								/>
							</li>
						{/each}
					</ul>
				</div>
			{:else}
				<Button
					type="button"
					disabled={busy}
					onclick={() => save({ status: 'completed', evidence_ids: selected })}
					tone="signal"
				>
					{selected.length > 1
						? tr('Połącz i zakończ', 'Combine and complete')
						: tr('Potwierdź wynik', 'Confirm match')}
				</Button>
			{/if}
			<div class="flex flex-wrap items-center gap-2">
				<Button href="/examinations?add">{tr('Dodaj wyniki', 'Add results')}</Button>
				{#if review}
					<Button href={`/supplements#product-${order.supplement_id}`}
						>{tr('Zobacz suplement', 'Open supplement')}</Button
					>
				{/if}
				<Button type="button" tone="ghost" disabled={busy} onclick={() => (canceling = true)}
					>{review
						? tr('Odwołaj ocenę', 'Cancel review')
						: tr('Usuń z planu', 'Cancel order')}</Button
				>
			</div>
			<div>
				<Disclosure summary={review ? tr('Zmień ocenę', 'Edit review') : tr('Edytuj', 'Edit plan')}>
					{#if review}
						<ReviewEditor {order} {busy} {save} {names} />
					{:else}
						<PlanEditor {order} {busy} {save} {names} />
					{/if}
				</Disclosure>
				<Disclosure
					summary={review
						? tr('Odłóż', 'Snooze')
						: tr('Odłóż lub oznacz jako zrobione', 'Defer or complete')}
				>
					<div class="grid gap-4 sm:grid-cols-2">
						<form
							class="grid content-start gap-2"
							onsubmit={(e) => {
								e.preventDefault();
								save({ defer_until: new FormData(e.currentTarget).get('date') });
							}}
						>
							<label class="field-label"
								><span>{tr('Nowy, późniejszy termin', 'New, later due date')}</span><input
									type="date"
									class="native-field"
									name="date"
									required
								/></label
							>
							<Button disabled={busy} type="submit">{tr('Odłóż', 'Defer')}</Button>
						</form>
						{#if !review}
							<form
								class="grid content-start gap-2"
								onsubmit={(e) => {
									e.preventDefault();
									save({
										status: 'completed',
										completed_on: new FormData(e.currentTarget).get('date')
									});
								}}
							>
								<label class="field-label"
									><span>{tr('Data wykonania bez wyniku', 'Completed without a result')}</span
									><input
										type="date"
										class="native-field"
										name="date"
										min={order.requested_on}
										max={order.today}
										required
									/></label
								>
								<Button disabled={busy} type="submit"
									>{tr('Oznacz jako zrobione', 'Mark as done')}</Button
								>
							</form>
						{/if}
					</div>
				</Disclosure>
			</div>
		</div>
	</Disclosure>
	{#if urgent}
		<div class="standing">
			<Pill tone={overdue(order) ? 'danger' : due ? 'warning' : 'neutral'}>{dueLabel(order)}</Pill>
			{#if order.candidates.length}<Pill tone="info"
					>{tr('Są pasujące wyniki', 'Results to match')}</Pill
				>{/if}
		</div>
	{/if}
</li>

<style>
	.row {
		scroll-margin-block-start: 4rem;
		display: flex;
		flex-direction: column;
		gap: var(--sui-space-1);
		padding-block: var(--sui-space-2);
	}
	.row + :global(.row) {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	.standing {
		order: -1;
		padding-block-start: var(--sui-space-1);
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--sui-space-1) var(--sui-space-2);
		padding-inline-start: calc(var(--sui-icon-xs) + var(--sui-space-2));
	}
</style>
