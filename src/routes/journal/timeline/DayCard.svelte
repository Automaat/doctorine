<script lang="ts">
	import { clockText, type Day } from './timeline';
	let { day }: { day: Day } = $props();
	const status: Record<string, string> = {
		absent: 'No clock evidence',
		stale: 'Stale · previous day only',
		unknown: 'Offset unknown',
		profile: 'Profile fallback',
		device: 'Device evidence'
	};
</script>

<article class="space-y-2 rounded-md border border-line bg-surface p-4 wrap-anywhere">
	<header class="flex flex-wrap justify-between gap-2">
		<h3 class="font-semibold">{day.day} · {day.labels?.join(' · ') || 'No manual label'}</h3>
		{#each day.after_return ?? [] as n}<strong>Recovery · Day {n} after return</strong>{/each}
	</header>
	{#if day.conflicts?.length}<p class="font-semibold">
			Conflicting evidence · {day.conflicts.join(' · ')}
		</p>{/if}
	{#each day.signals ?? [] as signal}
		<p>
			{signal.source} suggests {signal.label}{signal.as_of !== day.day
				? ' · Stale since ' + signal.as_of
				: ''}
		</p>
	{/each}
	<div class="grid gap-3 text-sm sm:grid-cols-2">
		<div>
			<h4 class="font-semibold">Measurements</h4>
			{#each day.readings ?? [] as r}
				<p>
					{r.metric} · {r.definition.replaceAll('_', ' ')} · {Number(r.value.toFixed(2))}
					{r.unit}
				</p>
				<p class="text-secondary">
					{r.source_id} / {r.profile} · {r.quality} · {r.alignment} day{r.original_day !== day.day
						? ' (source ' + r.original_day + ')'
						: ''}
				</p>
			{:else}<p class="text-secondary">No measurements</p>{/each}
		</div>
		<div>
			<h4 class="font-semibold">Journal</h4>
			{#each day.ratings ?? [] as r}
				<p>
					{#if r.mood}Mood {r.mood}/5
					{/if}{#if r.energy}Energy {r.energy}/5
					{/if}{#if r.recovery}Recovery {r.recovery}/5{/if}
				</p>
				<p class="text-secondary">{r.source} · {r.observed_at.slice(11)}</p>
			{:else}<p class="text-secondary">No ratings</p>{/each}
		</div>
	</div>
	{#if day.clocks?.length}
		<details class="text-sm">
			<summary class="cursor-pointer"
				>{status[day.clock_status]} · {day.clocks.length} intervals</summary
			>
			{#each day.clocks as c}
				<p class="mt-2">
					{c.kind}
					{c.category ?? ''} · {c.source_id} / {c.profile} · Profile day {c.day}
				</p>
				<p>
					{clockText(c.started_at, c.start_offset_minutes, c.start_provenance)} → {clockText(
						c.ended_at,
						c.end_offset_minutes,
						c.end_provenance
					)}
				</p>
			{/each}
		</details>
	{:else}<p class="text-sm text-secondary">{status[day.clock_status]}</p>{/if}
</article>
