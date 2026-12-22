<script lang="ts">
	import { Button } from '@smykla-skalski/sui';
	import { api } from '$lib/apiClient';
	import {
		localDate,
		quantity,
		componentName,
		ingredientText,
		doseText,
		type Day
	} from '$lib/supplements';
	import { onMount } from 'svelte';
	import Checks from './Checks.svelte';

	let from = $state('');
	let index = $state(0);
	let today = $state('');
	let days = $state<Day[]>([]);
	let error = $state(false);
	let current = $derived(days[index]);

	onMount(() => {
		today = localDate();
		from = today;
		const timer = setInterval(() => {
			const now = localDate();
			if (today !== now) {
				if (from === today) {
					from = now;
					index = 0;
				}
				today = now;
			}
		}, 30000);
		return () => clearInterval(timer);
	});

	$effect(() => {
		days = [];
		error = false;
		if (!from) return;
		const controller = new AbortController();
		api
			.get<Day[]>('/api/supplements/preview', { query: { from }, signal: controller.signal })
			.then((result) => {
				if (!controller.signal.aborted) days = result;
			})
			.catch(() => {
				if (!controller.signal.aborted) error = true;
			});
		return () => controller.abort();
	});
</script>

<section class="space-y-4 rounded-md border border-line bg-surface p-4 wrap-anywhere">
	<div class="flex flex-wrap items-center justify-between gap-3">
		<h2 class="font-semibold">Seven-day preview</h2>
		<label class="flex items-center gap-2 text-sm whitespace-nowrap"
			>From
			<input
				class="native-field w-auto"
				type="date"
				bind:value={from}
				onchange={() => (index = 0)}
			/></label
		>
	</div>
	{#if error}<p role="alert">Could not load the schedule.</p>
	{:else if current}
		<div class="grid grid-cols-[repeat(auto-fit,minmax(min(100%,6.5rem),1fr))] gap-1">
			{#each days as day, i}
				<Button
					type="button"
					tone={i === index ? 'signal' : 'default'}
					aria-pressed={i === index}
					onclick={() => (index = i)}
				>
					<span class="block font-semibold"
						>{from === today && i === 0
							? 'Today'
							: from === today && i === 1
								? 'Tomorrow'
								: new Date(day.date + 'T12:00:00').toLocaleDateString('en', {
										weekday: 'short'
									})}</span
					>
					{day.date.slice(5)}
				</Button>
			{/each}
		</div>
		<h3 class="font-semibold">Planned for {current.date}</h3>
		{#each current.products as entry}
			<div class="border-t border-line pt-2 text-sm">
				<div class="flex flex-wrap justify-between gap-1">
					<strong>{entry.name} · {entry.phase}</strong><span>{doseText(entry.dose)}</span>
				</div>
				<p class="text-secondary">
					Product day total · {quantity(entry.product)} · Cycle average / day ·
					{quantity({ amount: entry.product_cycle_average, unit: entry.product.unit })}
				</p>
				<p class="text-secondary">
					Active ingredients · {ingredientText(entry.components) || 'Unknown'}
				</p>
			</div>
		{:else}
			<p class="text-sm text-secondary">No active schedules for this date.</p>
		{/each}
		{#if current.totals.length}
			<div class="table-cards">
				<table class="data-table table-fixed">
					<thead
						><tr><th>Active ingredient</th><th>Day total</th><th>Cycle average / day</th></tr
						></thead
					>
					<tbody>
						{#each current.totals as total}
							<tr>
								<td data-label="Active ingredient">{componentName(total)}</td>
								<td data-label="Day total">{quantity(total)}</td>
								<td data-label="Cycle average / day"
									>{quantity({ amount: total.cycle_average, unit: total.unit })}</td
								>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
			<p class="text-xs text-secondary">
				Only listed ingredients count. Matching names and compatible units are combined. Cycle
				averages use the schedules in effect on this date, including days off.
			</p>
		{/if}
		{#if current.products.length}
			{#if current.levothyroxine && current.elemental_mg}
				<Checks day={current} />
			{:else}
				<p>Schedule checks unavailable.</p>
			{/if}
		{/if}
	{:else if from}<p>Loading schedule…</p>
	{/if}
</section>
