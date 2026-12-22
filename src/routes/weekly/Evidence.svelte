<script lang="ts">
	import { Link, Section } from '@smykla-skalski/sui';
	import type { PageData } from './$types';
	import { aligned, format, identity, localStamp, source, type Series } from './review';

	let {
		data,
		series,
		choose
	}: { data: PageData; series: Series[]; choose: (day: string, id: string) => void } = $props();
</script>

<Section title="Daily records"
	><div class="space-y-3">
		<p>
			Sleep uses the wake date. Weight defaults to the latest reading from the preferred source.
			Select another weigh-in to recalculate this view only.
		</p>
		{#if !data.samples}<p>Alternative readings unavailable.</p>{/if}
		{#if !data.nights}
			<p>Room history unavailable.</p>
		{:else if !data.nights.length}
			<p>No bedroom data. <Link href="/settings">Room settings</Link></p>
		{/if}
		{#each [...data.days].reverse() as day, i (day)}
			{const index = $derived(13 - i)}
			{const weight = $derived(series.find((s) => s.metric === 'weight')!.points[index])}
			{const sleep = $derived(series.find((s) => s.metric === 'sleep')!.points[index])}
			{const night = $derived(data.nights?.find((n) => n.day === day))}
			{const changes = $derived(series.filter((s) => s.points[index].changed))}
			{const gap = $derived(series.filter((s) => s.points[index].value === null))}
			{#if i === 7}<h3 class="pt-3 font-semibold">Previous seven days</h3>{/if}
			<article id={'day-' + day} class="scroll-mt-16 space-y-2 border-t border-line pt-3">
				<div class="flex flex-wrap items-baseline gap-x-4 gap-y-1">
					<h3 class="font-bold">{day}</h3>
					<span>Weight · {format(weight.value, 'kg')}</span>
					<span>Sleep · {format(sleep.value, 'min')}</span>
					<span
						>Steps · {format(
							series.find((s) => s.metric === 'steps')!.points[index].value,
							'count'
						)}</span
					>
				</div>
				{#if changes.length}
					<p class="font-semibold text-link">
						Source changed · {changes.map((s) => s.label).join(', ')}
					</p>
				{/if}
				{#if weight.options.length > 1}
					<label class="field-label max-w-full">
						<span>Weigh-in for {day}</span>
						<select
							class="native-field min-h-11 w-full min-w-0 max-w-full"
							value={identity(weight.rows[0])}
							onchange={(e) => choose(day, e.currentTarget.value)}
						>
							{#each weight.options as row}
								<option value={identity(row)}
									>{format(row.value, row.unit)} · {source(row)} · {localStamp(row)} · #{row.sample_id}</option
								>
							{/each}
						</select>
					</label>
				{/if}
				{#if night}
					<p>
						CO₂ · {night.room_id} · {night.fallback
							? 'Fallback window, no measured sleep interval'
							: aligned(sleep.rows[0], night)
								? 'During sleep'
								: 'Sleep match unavailable'}
						· {night.average_ppm === null
							? 'No average'
							: 'Average ' + format(night.average_ppm, 'ppm')}
						· {night.peak_ppm === null ? 'No peak' : 'Peak ' + format(night.peak_ppm, 'ppm')}
						· {Math.round(night.covered_seconds / 60)}/{Math.round(night.duration_seconds / 60)} min covered
					</p>
				{/if}
				<details>
					<summary class="cursor-pointer py-2 font-medium"
						>Sources and gaps · {series.length - gap.length}/{series.length} metrics</summary
					>
					{#if gap.length}<p class="text-secondary">
							Missing · {gap.map((s) => s.label).join(', ')}
						</p>{/if}
					{#each series as item}
						{#each item.points[index].rows as row}
							<p class="mt-1">
								<strong>{item.label} · {format(row.value, row.unit)}</strong> · {source(row)} · {row.quality}
								{#if row.source_id === 'manual'}
									· <Link href={'/weights#weight-' + row.sample_id}>Manage manual weight</Link>
								{:else}
									· {row.observed_at}
									{row.ended_at ? '– ' + row.ended_at : ''} · {row.timezone} · #{row.sample_id} · Revision
									{row.revision}{row.revision > 1 ? ' (corrected)' : ''}
								{/if}
							</p>
						{/each}
					{/each}
					{#if night}
						<p class="mt-1">
							<Link href="/settings">Home Assistant</Link> · {night.start} – {night.end}
						</p>
					{/if}
				</details>
			</article>
		{/each}
	</div></Section
>
