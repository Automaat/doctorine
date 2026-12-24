<script lang="ts">
	import { Disclosure, FormError, Link } from '@smykla-skalski/sui';
	import { invalidateAll } from '$app/navigation';
	import { api } from '$lib/apiClient';
	import FollowUpItem from '$lib/FollowUpItem.svelte';
	import { formatDate } from '$lib/format';
	import { count, tr } from '$lib/i18n';
	import ReviewEditor from '$lib/ReviewEditor.svelte';
	import { testName, updatePath, type TestNames } from '$lib/testOrders';
	import type { Revision, Evidence } from '$lib/supplements';
	import type { TestOrder } from '$lib/types';

	let {
		id,
		current,
		today,
		evidence,
		review
	}: {
		id: number;
		current: Revision;
		today: string;
		evidence: Evidence[];
		review?: TestOrder;
	} = $props();
	let busy = $state(false);
	let failure = $state('');
	const linked = $derived([
		...new Set(evidence.filter((e) => current.result_ids.includes(e.id)).map((e) => e.test_key))
	]);
	const tests = $derived(review?.test_keys ?? linked);
	const last = $derived(evidence.find((e) => e.exam_date <= today && tests.includes(e.test_key)));
	/** The server lists results newest first, so each key keeps its newest name. */
	const names: TestNames = $derived(
		Object.fromEntries(evidence.toReversed().map((e) => [e.test_key, e.name]))
	);
	const elapsed = $derived(
		current.plan ? (Date.parse(today) - Date.parse(current.plan.anchor)) / 86400000 : 0
	);

	async function save(body: object) {
		if (busy) return;
		busy = true;
		failure = '';
		try {
			if (review?.status === 'requested')
				await api.patch(updatePath(review), { ...body, revision: review.revision });
			else
				await api.post(`/api/supplements/${id}/reviews`, { ...body, revision: current.revision });
			await invalidateAll();
		} catch (error) {
			failure =
				error instanceof Error
					? error.message
					: tr(
							'Nie udało się zapisać oceny. Odśwież stronę i spróbuj ponownie',
							'Cannot save review. Refresh and retry.'
						);
		} finally {
			busy = false;
		}
	}
</script>

<section class="grid gap-2">
	<h4 class="font-semibold">{tr('Ocena', 'Reassessment')}</h4>
	{#if current.plan}
		<p>
			{elapsed
				? `${count(elapsed, ['dzień', 'dni', 'dni'], ['day', 'days'])} ${tr('od', 'since')} ${formatDate(current.plan.anchor)}`
				: tr('Plan zaczyna się dziś', 'The schedule starts today')}{#if current.plan.purpose}. {tr(
					'Cel',
					'Purpose'
				)} · {current.plan.purpose}{/if}
		</p>
	{/if}
	{#if last}
		<p>
			{tr('Ostatni powiązany wynik', 'Last relevant result')} ·
			<Link href={`/examinations/${last.examination_id}`}
				>{testName(last.test_key, names)}, {formatDate(last.exam_date)}</Link
			>
		</p>
	{:else if tests.length}
		<p>
			{tr(
				'Nie ma jeszcze potwierdzonych wyników tych badań.',
				'No confirmed results for these tests yet.'
			)}
		</p>
	{/if}
	{#if failure}<FormError message={failure} />{/if}
	{#if review?.status === 'requested'}
		<ul role="list"><FollowUpItem order={review} {save} {busy} {names} /></ul>
	{:else}
		{#if review?.status === 'completed'}
			<p>
				{tr('Oceniono na podstawie wyników z', 'Reviewed with results from')}
				{formatDate(review.completed_on)}
			</p>
		{:else if review?.status === 'canceled'}
			<p>{tr('Ocena odwołana', 'Review canceled')}</p>
		{/if}
		<Disclosure summary={tr('Zaplanuj ocenę', 'Plan a review')}>
			<ReviewEditor {busy} {save} {names} suggested={linked} />
		</Disclosure>
	{/if}
</section>
