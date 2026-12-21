<script lang="ts">
	import { dayOfPlan, formatScore, type Experiment } from '$lib/experiments';

	let { experiment }: { experiment: Experiment } = $props();
	const plan = $derived(experiment.plan);
	const rows = $derived([experiment.all, experiment.unflagged]);
</script>

<section class="dashboard-panel space-y-4">
	<h2 class="section-title">Weekly results</h2>
	<p class="text-sm text-surface-600">
		Mean score and number of days. Missing days stay empty. A missed routine or a confounder flags
		that day.
	</p>
	<table class="w-full text-right text-sm tabular-nums">
		<thead><tr><th class="text-left">Week of</th><th>All days</th><th>Unflagged</th></tr></thead>
		<tbody>
			{#each plan.order.split('') as condition, i}
				<tr class="border-b border-surface-100">
					<th scope="row" class="py-3 text-left font-medium"
						>{condition} · {dayOfPlan(plan.start_on, i * 7)}</th
					>
					{#each rows as row}
						<td
							>{formatScore(row.weeks[i].mean)}
							<span class="text-surface-600">({row.weeks[i].count})</span></td
						>
					{/each}
				</tr>
			{/each}
			<tr class="font-semibold"
				><th class="pt-3 text-left">B − A</th>
				{#each rows as row}<td class="pt-3">{formatScore(row.difference)}</td>{/each}</tr
			>
		</tbody>
	</table>
	<p class="text-sm">
		B − A compares all recorded scores in each routine. A difference of +{plan.threshold} or more meets
		your threshold.
	</p>
	{#each rows as row, i}
		<div class="rounded-lg bg-surface-50 p-3 text-sm">
			<h3 class="font-semibold">{i === 0 ? 'All days' : 'Unflagged days'}</h3>
			{row.conclusion || 'No conclusion. ' + row.reason}
		</div>
	{/each}
	<p class="text-xs text-surface-600">
		Each comparison needs at least five entries in every week. These observations cannot establish
		cause or diagnose a condition.
	</p>
</section>
