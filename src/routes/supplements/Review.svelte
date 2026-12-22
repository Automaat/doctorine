<script lang="ts">
	import { FormError, Link } from '@smykla-skalski/sui';
	import { invalidateAll } from '$app/navigation';
	import { api } from '$lib/apiClient';
	import FollowUpItem from '$lib/FollowUpItem.svelte';
	import ReviewEditor from '$lib/ReviewEditor.svelte';
	import { updatePath } from '$lib/testOrders';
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
	let linked = $derived([
		...new Set(evidence.filter((e) => current.result_ids.includes(e.id)).map((e) => e.test_key))
	]);
	let tests = $derived(review?.test_keys ?? linked);
	let last = $derived(evidence.find((e) => e.exam_date <= today && tests.includes(e.test_key)));
	let elapsed = $derived(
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
			failure = error instanceof Error ? error.message : 'Cannot save review. Refresh and retry.';
		} finally {
			busy = false;
		}
	}
</script>

<section class="space-y-2 rounded-md bg-canvas p-3 text-sm">
	<h4 class="font-semibold">
		Reassessment · {elapsed}
		{elapsed === 1 ? 'day' : 'days'} since {current.plan?.anchor}
	</h4>
	<p>Purpose · {current.plan?.purpose || 'Not recorded'}</p>
	{#if last}
		<p>
			Last relevant result · <Link href={`/examinations/${last.examination_id}`}
				>{last.exam_date} · {last.name} ({last.test_key})</Link
			>
		</p>
	{:else if tests.length}
		<p>No confirmed results for these tests yet.</p>
	{/if}
	{#if failure}<FormError message={failure} />{/if}
	{#if review?.status === 'requested'}
		<ul><FollowUpItem order={review} {save} {busy} /></ul>
	{:else}
		{#if review?.status === 'completed'}
			<p>Reviewed with results from {review.completed_on}</p>
		{:else if review?.status === 'canceled'}
			<p>Review canceled</p>
		{/if}
		<details>
			<summary class="cursor-pointer font-semibold text-link">Plan a review</summary>
			<ReviewEditor {busy} {save} suggested={linked} />
		</details>
	{/if}
</section>
