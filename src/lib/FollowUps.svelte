<script lang="ts">
	import { Button, EmptyState, FormError, Link, Modal, Section, toast } from '@smykla-skalski/sui';
	import { invalidateAll } from '$app/navigation';
	import { api } from '$lib/apiClient';
	import FollowUpItem from '$lib/FollowUpItem.svelte';
	import { formatDate } from '$lib/format';
	import { tr } from '$lib/i18n';
	import PlanEditor from '$lib/PlanEditor.svelte';
	import { nowQueue, testName, updatePath, type TestNames } from '$lib/testOrders';
	import type { TestOrder } from '$lib/types';

	let { orders, names = {} }: { orders: TestOrder[]; names?: TestNames } = $props();
	let adding = $state(false);
	let busy = $state(false);
	let failure = $state('');
	type Change = Omit<TestOrder, 'candidates' | 'today' | 'requirements'> & {
		changed_at: string;
		available_evidence_ids: number[];
	};
	let history = $state<Change[] | null>(null);
	const sorted = $derived(
		[...orders].sort(
			(a, b) =>
				Number(nowQueue(b)) - Number(nowQueue(a)) ||
				(a.due_on ?? '9999').localeCompare(b.due_on ?? '9999')
		)
	);

	async function save(body: object, order?: TestOrder) {
		if (busy) return;
		busy = true;
		failure = '';
		try {
			if (order) await api.patch(updatePath(order), { ...body, revision: order.revision });
			else await api.post('/api/test-orders', body);
			history = null;
			adding = false;
			await invalidateAll();
			toast({ title: tr('Plan zapisany', 'Plan saved') });
		} catch (error) {
			failure =
				error instanceof Error
					? error.message
					: tr('Nie udało się zapisać planu', 'Could not save this plan');
		} finally {
			busy = false;
		}
	}

	async function toggleHistory() {
		if (history) {
			history = null;
			return;
		}
		busy = true;
		failure = '';
		try {
			history = await api.get<Change[]>('/api/test-orders/history');
		} catch {
			failure = tr('Nie udało się wczytać historii planu', 'Could not load plan history');
		} finally {
			busy = false;
		}
	}

	function standing(change: Change) {
		if (change.status === 'completed') return tr('zrobione', 'completed');
		if (change.status === 'canceled') return tr('odwołane', 'canceled');
		return tr('zaplanowane', 'planned');
	}
</script>

{#snippet add()}
	<Button type="button" onclick={() => (adding = true)}
		>{tr('Zaplanuj badanie', 'Add follow-up')}</Button
	>
{/snippet}

<Section
	id="follow-ups"
	title={tr('Plan badań', 'Follow-up plan')}
	count={orders.length || undefined}
	actions={orders.length ? add : undefined}
>
	{#if failure && !adding}<FormError message={failure} />{/if}
	{#if sorted.length}
		<ul role="list">
			{#each sorted as order (order.id + '-' + order.revision)}
				<FollowUpItem {order} {busy} {names} save={(body) => save(body, order)} />
			{/each}
		</ul>
	{:else}
		<EmptyState
			title={tr('Nic nie jest zaplanowane', 'Nothing is planned')}
			description={tr(
				'Zaplanuj kontrolne badanie, a przypomnimy o nim tutaj',
				'Plan a follow-up test and it will wait for you here'
			)}
			action={add}
		/>
	{/if}
	<div class="mt-2">
		<Button
			type="button"
			tone="ghost"
			disabled={busy}
			onclick={toggleHistory}
			aria-expanded={!!history}
			>{history
				? tr('Ukryj historię planu', 'Hide plan history')
				: tr('Historia planu', 'View plan history')}</Button
		>
	</div>
	{#if history}
		<ol class="mt-2 grid gap-3 text-sm" role="list">
			{#each history as change (change.id + '-' + change.revision)}
				<li>
					<p class="font-medium">
						{change.reason || change.test_keys.map((key) => testName(key, names)).join(', ')} · {standing(
							change
						)}
					</p>
					<p class="text-secondary">
						{formatDate(change.changed_at)}
						{#if change.due_on}
							· {tr('termin', 'due')} {formatDate(change.due_on)}{/if}
						{#if change.completed_on}
							· {tr('wykonano', 'done')} {formatDate(change.completed_on)}{/if}
						{#each change.evidence_ids as id}
							{#if change.available_evidence_ids.includes(id)}
								· <Link href={`/examinations/${id}`}>{tr('badanie', 'exam')} {id}</Link>
							{:else}
								· {tr('badanie usunięte', 'exam removed')}
							{/if}
						{/each}
					</p>
				</li>
			{:else}
				<li>{tr('Brak zmian', 'No changes yet')}</li>
			{/each}
		</ol>
	{/if}
</Section>

<Modal
	bind:open={adding}
	title={tr('Zaplanuj badanie', 'Add follow-up')}
	description={tr(
		'Wyniki, które potem dodasz, same odhaczą to badanie',
		'Results you add later will complete it on their own'
	)}
	{busy}
	error={(adding && failure) || undefined}
>
	{#if adding}<PlanEditor {busy} {names} save={(body) => save(body)} />{/if}
</Modal>
