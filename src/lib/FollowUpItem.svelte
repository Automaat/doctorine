<script lang="ts">
	import type { TestOrder } from '$lib/types';
	import { dueLabel, missing, requirementLabel } from '$lib/testOrders';
	import PlanEditor from '$lib/PlanEditor.svelte';
	import ReviewEditor from '$lib/ReviewEditor.svelte';
	let {
		order,
		busy,
		save
	}: { order: TestOrder; busy: boolean; save: (body: object) => Promise<void> } = $props();
	let selected = $state<number[]>([]);
	let remaining = $derived(missing(order, selected));
	let unavailable = $derived(
		missing(
			order,
			order.candidates.map((c) => c.id)
		)
	);
</script>

<li
	id={`order-${order.id}`}
	class="grid min-w-0 scroll-mt-16 gap-2 border-t border-surface-200 py-4 text-sm"
>
	<div class="flex flex-wrap justify-between gap-2">
		<h4 class="break-words font-semibold">
			{order.reason || requirementLabel(order.requirements)}
		</h4>
		<span class={['font-semibold', { 'text-red-700': order.due_on && order.due_on < order.today }]}
			>{dueLabel(order)}</span
		>
	</div>
	{#if order.supplement_id}
		<div class="flex flex-wrap gap-2">
			<a href={`/supplements#product-${order.supplement_id}`} class="underline"
				>Purpose and history</a
			>
			<span>Include in digest · {order.supplement_digest ? 'Yes' : 'No'}</span>
		</div>
		{#if unavailable.length && order.candidates.length}
			<p><b>Missing results</b> {requirementLabel(unavailable)}</p>
		{/if}
	{/if}
	<div class="text-xs text-surface-600">
		{order.source} · Cycle from {order.requested_on} · {order.cadence_months
			? `Every ${order.cadence_months} months`
			: 'One-time'}
		{#if order.due_on}
			· {order.date_source}{/if}
	</div>
	{#if order.preparation}<p class="whitespace-pre-wrap break-words">
			<b>Preparation</b>
			{order.preparation}
		</p>{/if}
	{#if order.manual_only}
		<p>Manual confirmation required · {requirementLabel(order.requirements)}</p>
	{:else}
		{#if order.candidates.length}
			<fieldset class="space-y-2">
				<legend class="mb-1 font-medium">Choose results for order #{order.id}</legend>
				{#each order.candidates as candidate (candidate.id)}
					<div class="flex flex-wrap items-center gap-2">
						<label class="flex items-center gap-2 break-all"
							><input
								class="checkbox"
								type="checkbox"
								value={candidate.id}
								bind:group={selected}
							/>{candidate.date} · {candidate.keys.join(', ')}</label
						>
						<a class="underline" href={`/examinations/${candidate.id}`}>View #{candidate.id}</a>
					</div>
				{/each}
			</fieldset>
		{/if}
		{#if remaining.length}
			<p class="break-words">
				<b>{order.candidates.length ? 'Missing from selection' : 'Missing results'}</b>
				{requirementLabel(remaining)}
			</p>
		{:else}
			<button
				type="button"
				class="btn preset-filled-primary-500 w-fit"
				disabled={busy}
				onclick={() => save({ status: 'completed', evidence_ids: selected })}
			>
				{selected.length > 1 ? 'Combine and complete' : 'Confirm match'}
			</button>
		{/if}
	{/if}
	<div class="flex flex-wrap items-center gap-3">
		<a href="/examinations" class="underline">Add results</a>
		<span class="text-surface-600">#{order.id}</span>
	</div>
	<details>
		<summary class="cursor-pointer font-medium"
			>{order.supplement_id ? 'Reschedule or edit review' : 'Edit plan'}</summary
		>
		{#if order.supplement_id}
			<ReviewEditor {order} {busy} {save} />
		{:else}
			<PlanEditor {order} {busy} {save} />
		{/if}
	</details>
	<details>
		<summary class="cursor-pointer font-medium"
			>{order.supplement_id ? 'Snooze or cancel review' : 'Defer, complete or cancel'}</summary
		>
		<div class="mt-3 grid gap-3 sm:grid-cols-2">
			<form
				class="grid gap-2"
				onsubmit={(e) => {
					e.preventDefault();
					save({ defer_until: new FormData(e.currentTarget).get('date') });
				}}
			>
				<label class="label"
					>New, later due date<input type="date" class="input" name="date" required /></label
				>
				<button disabled={busy} class="btn preset-tonal-primary-500 w-fit" type="submit"
					>{order.supplement_id ? 'Snooze' : 'Defer'}</button
				>
			</form>
			{#if !order.supplement_id}
				<form
					class="grid gap-2"
					onsubmit={(e) => {
						e.preventDefault();
						save({ status: 'completed', completed_on: new FormData(e.currentTarget).get('date') });
					}}
				>
					<label class="label"
						>Completed without a result link<input
							type="date"
							class="input"
							name="date"
							min={order.requested_on}
							max={order.today}
							required
						/></label
					>
					<button disabled={busy} class="btn preset-tonal-primary-500 w-fit" type="submit"
						>Confirm completion</button
					>
				</form>
			{/if}
		</div>
		<button
			type="button"
			class="mt-3 btn preset-tonal-error-500"
			disabled={busy}
			onclick={() => {
				if (
					confirm(
						order.supplement_id
							? 'Cancel this review? The supplement schedule will stay unchanged.'
							: 'Cancel this order and stop future repeats?'
					)
				)
					save({ status: 'canceled' });
			}}>{order.supplement_id ? 'Cancel review' : 'Cancel order'}</button
		>
	</details>
</li>
