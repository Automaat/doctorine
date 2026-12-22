<script lang="ts">
	import { Button, FormError, Link } from '@smykla-skalski/sui';
	import { invalidateAll } from '$app/navigation';
	import { CalendarCheck } from 'lucide-svelte';
	import { api } from '$lib/apiClient';
	import type { TestOrder } from '$lib/types';
	import { nowQueue, updatePath } from '$lib/testOrders';
	import PlanEditor from '$lib/PlanEditor.svelte';
	import FollowUpItem from '$lib/FollowUpItem.svelte';

	let { orders }: { orders: TestOrder[] } = $props();
	let adding = $state(false);
	let busy = $state(false);
	let failure = $state('');
	type Change = Omit<TestOrder, 'candidates' | 'today' | 'requirements'> & {
		changed_at: string;
		available_evidence_ids: number[];
	};
	let history = $state<Change[] | null>(null);
	const sorted = $derived(
		[...orders].sort((a, b) => (a.due_on ?? '9999').localeCompare(b.due_on ?? '9999'))
	);
	const sections = $derived([
		{ title: 'Now', items: sorted.filter(nowQueue) },
		{ title: 'Upcoming and undated', items: sorted.filter((o) => !nowQueue(o)) }
	]);

	async function save(body: object, order?: TestOrder) {
		if (busy) return;
		busy = true;
		failure = '';
		try {
			if (order) await api.patch(updatePath(order), { ...body, revision: order.revision });
			else await api.post('/api/test-orders', body);
			history = null;
			await invalidateAll();
			if (!order) adding = false;
		} catch (error) {
			failure = error instanceof Error ? error.message : 'Could not save this plan.';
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
			failure = 'Could not load plan history.';
		} finally {
			busy = false;
		}
	}
</script>

<section class="panel" aria-label="Follow-up plan">
	<div class="flex flex-wrap items-center justify-between gap-3">
		<h2 class="section-title flex items-center gap-2">
			<CalendarCheck size={18} class="text-link" />Follow-up plan
		</h2>
		<Button
			type="button"
			aria-expanded={adding}
			disabled={busy}
			onclick={() => (adding = !adding)}
			tone="signal">{adding ? 'Close editor' : 'Add follow-up'}</Button
		>
	</div>
	{#if adding}<PlanEditor {busy} save={(body) => save(body)} />{/if}
	{#if failure}<FormError message={failure} />{/if}
	{#each sections as section}
		{#if section.items.length || section.title === 'Now'}
			<h3 class="mt-4 mb-2 font-semibold">{section.title} · {section.items.length}</h3>
			{#if section.items.length}
				<ul>
					{#each section.items as order (order.id + '-' + order.revision)}
						<FollowUpItem {order} {busy} save={(body) => save(body, order)} />
					{/each}
				</ul>
			{:else}
				<p class="mb-3 text-sm text-secondary">No results to review or orders due today.</p>
			{/if}
		{/if}
	{/each}
	<Button
		type="button"
		disabled={busy}
		onclick={toggleHistory}
		aria-expanded={!!history}
		tone="ghost"
	>
		{history ? 'Hide plan history' : 'View plan history'}
	</Button>
	{#if history}
		<ol class="mt-2 divide-y divide-line text-sm">
			{#each history as change (change.id + '-' + change.revision)}
				<li class="py-2 break-words">
					<div class="font-medium">
						#{change.id} · {change.reason || change.test_keys.join(', ')} · {change.status}
					</div>
					<div class="text-xs text-secondary">
						{change.changed_at.slice(0, 10)} · Revision {change.revision} · {change.date_source}
						{#if change.due_on}
							· Due {change.due_on}{/if}
						{#if change.completed_on}
							· Completed {change.completed_on}{/if}
						{#each change.evidence_ids as id}
							{#if change.available_evidence_ids.includes(id)}
								· <Link href={`/examinations/${id}`}>Exam #{id}</Link>
							{:else}
								· Exam removed
							{/if}
						{/each}
					</div>
				</li>
			{:else}
				<li>No changes yet.</li>
			{/each}
		</ol>
	{/if}
</section>
