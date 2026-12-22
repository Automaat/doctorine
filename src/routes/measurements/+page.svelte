<script lang="ts">
	import { Button, PageHeader, Section } from '@smykla-skalski/sui';
	import { source } from '../weekly/review';
	import { composition, history, series, stamp, valueText } from './history';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
	const range = $derived(data.range);
	const metric = $derived(data.selected[0]);
	const days = $derived(history(range.days, data.selected, data.rows ?? []));
	const covered = $derived(days.filter((day) => day.entries.length).length);

	function link(month: string) {
		return '/measurements?month=' + month + '&metric=' + metric;
	}
</script>

<svelte:head><title>Measurement history · Doctorine</title></svelte:head>

<div class="space-y-5 text-sm wrap-anywhere">
	<PageHeader
		title="Measurement history"
		description={range.from + ' – ' + range.to + ' · Local dates'}
	/>
	<div class="flex flex-wrap items-end justify-between gap-3">
		{#key data}
			<form class="flex min-w-0 flex-wrap items-end gap-2" method="GET">
				<label class="field-label min-w-0">
					<span>Measurement</span>
					<select class="native-field min-h-11" name="metric">
						{#each series as [key, , , label]}
							<option value={key} selected={key === metric}>{label}</option>
						{/each}
					</select>
				</label>
				<label class="field-label min-w-0">
					<span>Month</span>
					<input
						class="native-field min-h-11"
						name="month"
						type="month"
						value={range.month}
						min="0001-01"
						max={range.current}
						required
					/>
				</label>
				<Button type="submit">Show history</Button>
			</form>
		{/key}
		<nav aria-label="Browse months" class="flex flex-wrap gap-2">
			{#if range.previous}<Button href={link(range.previous)}>Previous month</Button>{/if}
			{#if range.next}
				<Button href={link(range.next)}>Next month</Button>
				<Button href={link(range.current)}>This month</Button>
			{/if}
		</nav>
	</div>

	<Section title={data.selected[3]}>
		{#if !data.rows}
			<p role="alert">History unavailable. Check your connection and try again.</p>
		{:else}
			<p role="status" class="font-semibold tabular-nums">
				{covered} of {days.length} days with readings
			</p>
			{#if !covered}
				<p class="mt-2">No readings for this month. Choose another month or measurement.</p>
			{:else}
				{#if metric === 'weight'}
					<p class="mt-1 text-secondary">
						Manual weight takes priority. Calculated masses use the weight from the same scale
						reading.
					</p>
				{:else if metric.startsWith('sleep')}
					<p class="mt-1 text-secondary">Listed by local wake date.</p>
				{/if}
				<ol class="mt-4 space-y-2 tabular-nums">
					{#each days as { day, entries }}
						<li class="grid gap-2 rounded-md bg-canvas p-3 sm:grid-cols-[8rem_minmax(0,1fr)]">
							<h3 class="font-semibold"><time datetime={day}>{day}</time></h3>
							<div class="min-w-0 space-y-3">
								{#each entries as { row, parts }, i}
									<article>
										<div class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
											<strong class="text-lg">{valueText(row)}</strong>
											{#if metric === 'weight'}<span
													>{i === 0 ? 'Daily weight' : 'Other weigh-in'}</span
												>{/if}
											<span>{source(row)} · {row.quality}</span>
										</div>
										<p class="text-secondary">{stamp(row)}</p>
										{#if parts}
											<dl class="mt-2 grid gap-2 sm:grid-cols-2 xl:grid-cols-4">
												{#each parts as part, index}
													<div>
														<dt class="text-secondary">{composition[index][3]}</dt>
														<dd>
															{#if part}
																{valueText(part)} · {part.quality === 'derived'
																	? 'Calculated'
																	: part.quality}
															{:else}
																Missing
															{/if}
														</dd>
													</div>
												{/each}
											</dl>
										{:else if metric === 'weight' && row.source_id === 'garmin-personal'}
											<p>Composition unavailable for this weigh-in.</p>
										{/if}
									</article>
								{:else}
									<span class="text-secondary">No reading</span>
								{/each}
							</div>
						</li>
					{/each}
				</ol>
			{/if}
		{/if}
	</Section>
</div>
