<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { onMount } from 'svelte';
	import { Plus } from 'lucide-svelte';
	import { quantity, ingredientText, doseText, localDate, type Revision } from '$lib/supplements';
	import type { PageData } from './$types';
	import ScheduleForm from './ScheduleForm.svelte';
	import Preview from './Preview.svelte';
	import Review from './Review.svelte';

	let { data }: { data: PageData } = $props();
	let editing = $state<{ id: number; action: Revision['action']; correction?: boolean }>();
	let today = $state('');
	onMount(() => {
		today = localDate();
		const timer = setInterval(() => (today = localDate()), 30000);
		return () => clearInterval(timer);
	});
	let error = $state('');
	let results = $derived(new Map(data.evidence.map((e) => [e.id, e])));

	async function close(saved: boolean) {
		editing = undefined;
		if (saved) {
			error = '';
			try {
				await invalidateAll();
			} catch {
				error = 'Saved. Refresh to see the new schedule.';
			}
		}
	}
	function actions(latest?: Revision): Revision['action'][] {
		if (!latest) return ['start'];
		if (latest.action === 'pause') return ['resume', 'stop'];
		if (latest.action === 'stop') return ['restart'];
		return ['change', 'pause', 'stop'];
	}
</script>

<section class="space-y-6">
	<div class="flex flex-wrap items-center justify-between gap-3">
		<div>
			<h1 class="page-title">Supplements</h1>
			<a class="text-sm font-semibold text-primary-700 hover:underline" href="/treatments"
				>Treatment history</a
			>
		</div>
		<button
			class="btn preset-filled-primary-500"
			type="button"
			disabled={!!editing}
			onclick={() => (editing = { id: 0, action: 'start' })}
			><Plus size={18} /> Add supplement</button
		>
	</div>
	{#if error}<p role="alert" class="text-error-700">{error}</p>{/if}
	{#if editing?.id === 0}<ScheduleForm action="start" evidence={data.evidence} {close} />{/if}
	{#if data.supplements.some((s) => s.history.length)}
		{#key data.supplements}<Preview />{/key}
	{/if}
	<div class="space-y-3">
		<h2 class="font-semibold">Products and history</h2>
		{#each data.supplements as item (item.id)}
			{const latest = $derived(item.history.at(-1))}
			<article
				id={`product-${item.id}`}
				class="scroll-mt-16 space-y-3 rounded-md border border-surface-200 bg-white p-4 wrap-anywhere"
			>
				<div class="flex flex-wrap items-center justify-between gap-3">
					<div>
						<h3 class="font-semibold">{item.name}</h3>
						{#if item.frequency || item.value}<p class="text-sm text-surface-700">
								Free text · {item.value} · {item.frequency}
							</p>{/if}
						{#if item.notes}<p class="text-sm whitespace-pre-wrap">{item.notes}</p>{/if}
					</div>
					<div class="flex flex-wrap gap-2">
						{#each actions(latest) as action}
							<button
								class="btn btn-sm preset-outlined-surface-300"
								type="button"
								disabled={!!editing}
								onclick={() => (editing = { id: item.id, action })}
							>
								{action === 'start' ? 'Add schedule' : action[0].toUpperCase() + action.slice(1)}
							</button>
						{/each}
						{#if latest}
							<button
								class="btn btn-sm preset-outlined-surface-300"
								type="button"
								disabled={!!editing}
								onclick={() => (editing = { id: item.id, action: latest.action, correction: true })}
							>
								Correct latest
							</button>
						{/if}
					</div>
				</div>
				{#if latest}
					<p class="text-sm">
						Latest revision · {latest.action} from {latest.effective_on}
						{#if latest.plan}
							· {[latest.plan.b ? 'Alternating A/B' : 'Daily', latest.plan.purpose]
								.filter(Boolean)
								.join(' · ')}
						{/if}
					</p>
					{#if today}
						{const current = $derived(
							item.history.findLast(
								(v, i) => !item.history[i + 1]?.correction && v.effective_on <= today
							)
						)}
						{#if current?.plan}
							{const review = $derived(
								data.reviews.find(
									(o) => o.supplement_id === item.id && o.supplement_revision === current?.revision
								)
							)}
							{#key [item.id, current.revision, review?.id, review?.revision, today].join('-')}
								<Review id={item.id} {today} {current} {review} evidence={data.evidence} />
							{/key}
						{/if}
					{/if}
					<details>
						<summary class="cursor-pointer text-sm font-semibold"
							>History ({item.history.length})</summary
						>
						<ol class="mt-2 space-y-3 text-sm">
							{#each item.history.toReversed() as v}
								<li class="space-y-1 border-t border-surface-200 pt-2">
									<p>
										<strong>{v.effective_on} · {v.action}</strong> · Revision {v.revision}
										{#if v.correction}
											· Corrects revision {v.revision - 1}{/if}
										{#if item.history[v.revision]?.correction}
											· Superseded{/if}
										{#if today}
											· Saved <time datetime={v.recorded_at}
												>{localDate(new Date(v.recorded_at))}</time
											>{/if}
									</p>
									{#if v.plan}
										{const p = $derived(v.plan)}
										{#if p.purpose}<p>{p.purpose}</p>{/if}
										<p>
											{p.b
												? `A from ${p.anchor} · ${doseText(p.a)} / B · ${doseText(p.b)}`
												: `Daily · ${doseText(p.a)}`}
										</p>
										<p>
											Per serving · Product {[quantity(p.product), ingredientText(p.components)]
												.filter(Boolean)
												.join(' · ')}
										</p>
									{/if}
									{#each v.result_ids as id}
										{const result = $derived(results.get(id))}
										{#if result}
											<a
												class="block font-semibold text-primary-700 hover:underline"
												href={`/examinations/${result.examination_id}`}
												>{result.exam_date} · {result.name} ({result.test_key})</a
											>
										{/if}
									{/each}
								</li>
							{/each}
						</ol>
					</details>
				{/if}
				{#if editing?.id === item.id}<ScheduleForm
						{item}
						action={editing.action}
						correction={editing.correction}
						evidence={data.evidence}
						{close}
					/>{/if}
			</article>
		{:else}<p class="text-sm text-surface-700">No supplements recorded.</p>
		{/each}
	</div>
</section>
