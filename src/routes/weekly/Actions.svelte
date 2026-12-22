<script lang="ts">
	import { Link, Section } from '@smykla-skalski/sui';
	import { habits, outcomes, experimentDays } from '$lib/experiments';
	import { dueLabel, nowQueue, requirementLabel } from '$lib/testOrders';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
	const orders = $derived(
		[...(data.plan.orders ?? [])].sort(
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
	<Section title="Next actions · current plan"
		><div class="space-y-3">
			{#if data.plan.unverified}
				<p>Follow-up ownership cannot be verified for this account.</p>
			{:else if !data.plan.orders}
				<p>Could not load follow-ups. Please try again.</p>
			{:else}
				{#each orders as order (order.id)}
					<div class="space-y-1 border-t border-line pt-2">
						<Link href={`/#order-${order.id}`}>
							{order.candidates.length
								? 'Review results'
								: nowQueue(order)
									? 'Follow up'
									: 'Plan ahead'} · {requirementLabel(order.requirements)}
						</Link>
						<p>{order.reason || order.source} · {dueLabel(order)}</p>
						{#each order.candidates as candidate}
							<Link href={`/examinations/${candidate.id}`} class="block"
								>{candidate.date} · {candidate.keys.join(', ')}</Link
							>
						{/each}
					</div>
				{:else}
					<p>No open follow-ups. <Link href="/">View plan</Link></p>
				{/each}
			{/if}
		</div></Section
	>
	<Section title="Habit experiments"
		><div class="space-y-3">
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
					<div class="space-y-1 border-t border-line pt-2">
						<Link href={`/experiments?id=${item.id}`}>{habits[item.plan.habit]}</Link>
						<p>
							{outcomes[item.plan.outcome]} · {item.plan.start_on} – {item.stopped_on ||
								item.end_on} ·
							{item.plan.time_zone}
						</p>
						<p>
							<strong
								>{item.decision ? 'Decision · ' + item.decision : 'No decision recorded'}</strong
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
						No habit experiment recorded. <Link href="/experiments">Plan an experiment</Link>
					</p>
				{/each}
			{/if}
		</div></Section
	>
</div>
