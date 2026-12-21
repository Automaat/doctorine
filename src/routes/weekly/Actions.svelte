<script lang="ts">
	import { habits, outcomes, experimentDays } from '$lib/experiments';
	import { dueLabel, nowQueue, requirementLabel } from '$lib/testOrders';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
	const orders = $derived(
		[...(data.orders ?? [])].sort(
			(a, b) =>
				Number(nowQueue(b)) - Number(nowQueue(a)) ||
				(a.due_on ?? '9999').localeCompare(b.due_on ?? '9999')
		)
	);
	const experiments = $derived(
		data.experiments?.filter(
			(item, i) => i === 0 || (item.plan.start_on <= data.days[13] && item.end_on >= data.days[7])
		)
	);
</script>

<div class="grid items-start gap-4 lg:grid-cols-2">
	<section class="dashboard-panel space-y-3">
		<h2 class="section-title">Next actions · current plan</h2>
		{#if !data.orders}
			<p>Follow-ups unavailable.</p>
		{:else}
			{#each orders as order (order.id)}
				<div class="space-y-1 border-t border-surface-200 pt-2">
					<a class="font-semibold text-primary-700 underline" href={`/#order-${order.id}`}>
						{order.candidates.length
							? 'Review results'
							: nowQueue(order)
								? 'Follow up'
								: 'Plan ahead'} · {requirementLabel(order.requirements)}
					</a>
					<p>{order.reason || order.source} · {dueLabel(order)}</p>
					{#each order.candidates as candidate}
						<a class="block underline" href={`/examinations/${candidate.id}`}
							>{candidate.date} · {candidate.keys.join(', ')}</a
						>
					{/each}
				</div>
			{:else}
				<p>No open follow-ups. <a class="underline" href="/">View plan</a></p>
			{/each}
		{/if}
	</section>
	<section class="dashboard-panel space-y-3">
		<h2 class="section-title">Habit experiments</h2>
		{#if !experiments}
			<p>Experiment history unavailable.</p>
		{:else}
			{#each experiments as item (item.id)}
				{const days = $derived(
					experimentDays(item.plan).filter(
						(d) =>
							d.date >= data.days[7] &&
							d.date <= data.days[13] &&
							d.date <= item.last_due &&
							(!item.stopped_on || d.date <= item.stopped_on)
					)
				)}
				<div class="space-y-1 border-t border-surface-200 pt-2">
					<a class="font-semibold text-primary-700 underline" href={`/experiments?id=${item.id}`}
						>{habits[item.plan.habit]}</a
					>
					<p>
						{outcomes[item.plan.outcome]} · {item.plan.start_on} – {item.stopped_on || item.end_on} ·
						{item.plan.time_zone}
					</p>
					<p>
						<strong>{item.decision ? 'Decision · ' + item.decision : 'No decision recorded'}</strong
						>
					</p>
					<p>All days · {item.all.conclusion || item.all.reason}</p>
					<p>Unflagged · {item.unflagged.conclusion || item.unflagged.reason}</p>
					{#if days.length}
						<details>
							<summary class="cursor-pointer py-2 font-medium"
								>Routine days this week · {days.filter((d) => item.entries[d.date])
									.length}/{days.length} logged</summary
							>
							{#each days as day}
								{const entry = $derived(item.entries[day.date])}
								<p>
									{day.date} · {day.group} · {entry ? entry.score + '/10' : 'Missing'}
									{#if entry && !entry.adhered}
										· Routine missed{/if}
									{#if entry?.confounder}
										· Flagged{/if}
								</p>
							{/each}
						</details>
					{/if}
				</div>
			{:else}
				<p>
					No habit experiment recorded. <a class="underline" href="/experiments"
						>Plan an experiment</a
					>
				</p>
			{/each}
		{/if}
	</section>
</div>
