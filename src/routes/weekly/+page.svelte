<script lang="ts">
	import { Button, Link, PageHeader, Section } from '@smykla-skalski/sui';
	import { delayed, format, reviewSeries, source } from './review';
	import Actions from './Actions.svelte';
	import Evidence from './Evidence.svelte';
	import WeeklyDigest from './WeeklyDigest.svelte';
	import WeightTrend from './WeightTrend.svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
	let choices = $state<Record<string, string>>({});
	const series = $derived(
		reviewSeries(
			data.days,
			data.daily ?? [],
			data.samples ?? [],
			data.nights ?? [],
			choices,
			data.clock
		)
	);
	const events = $derived(
		data.events?.filter(
			(e) => !e.effective_on || (e.effective_on >= data.days[0] && e.effective_on <= data.days[13])
		)
	);
	const partial = $derived(data.days[13] === data.clock.today);
</script>

<svelte:head><title>Weekly review · Doctorine</title></svelte:head>

<div class="space-y-5 text-sm wrap-anywhere">
	<PageHeader
		title="Weekly review"
		description={data.days[7] +
			' – ' +
			data.days[13] +
			(partial ? ' · Today is still in progress' : '')}
		>{#snippet actions()}<form class="flex min-w-0 flex-wrap items-end gap-2" method="GET">
				<label class="field-label min-w-0"
					><span>Week ending</span>
					<input
						name="end"
						type="date"
						class="native-field min-h-11"
						value={data.days[13]}
						min="0001-01-14"
						max={data.clock.today}
						required
					/></label
				>
				<Button type="submit">Show week</Button>
				{#if !partial}<Button href="/weekly">Today</Button>{/if}
			</form>{/snippet}</PageHeader
	>
	<Actions {data} />
	{#if data.user}
		{#key `${data.user.id}:${data.days[13]}:${data.clock.today}`}
			<WeeklyDigest account={data.user.id} end={data.days[13]} today={data.clock.today} />
		{/key}
	{/if}
	<Section title="Daily averages"
		><div class="space-y-3">
			<p>
				Compare {data.days[7]} – {data.days[13]} with {data.days[0]} – {data.days[6]}. Missing days
				stay empty. Change uses only matching weekdays{partial ? ', excluding today' : ''}.
			</p>
			{#if !data.daily}<p role="alert">
					Daily series unavailable. Only individual weight and sleep records can be shown.
				</p>{/if}
			<div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
				{#each series as item}
					<article class="rounded-md bg-canvas p-3 tabular-nums">
						<h3 class="font-semibold">{item.label}</h3>
						<p class="mt-1">
							<strong class="text-xl">{format(item.current.value, item.unit)}</strong> · {item
								.current.count}/{item.periodDays} days
						</p>
						<p>
							Previous · {format(item.prior.value, item.unit)} · {item.prior
								.count}/{item.periodDays} days
						</p>
						{#if item.excludedDays.length}
							<p class="text-secondary">
								Days still in progress · {item.excludedDays.join(', ')}. Both weeks skip these
								weekdays.
							</p>
						{/if}
						<p class="text-secondary">
							{item.change.count
								? 'Change ' +
									((item.change.value ?? 0) > 0 ? '+' : '') +
									format(item.change.value, item.unit) +
									' · ' +
									item.change.count +
									' paired'
								: 'No matching days'}
						</p>
					</article>
				{/each}
			</div>
			<WeightTrend series={series[0]} />
		</div></Section
	>
	<Section title="Changes and coverage"
		><div class="space-y-2">
			<p>
				These observations cannot establish cause. Check device changes and gaps before comparing
				weeks.
			</p>
			{#if !events}
				<p>Treatment history unavailable.</p>
			{:else}
				{#each events as event}
					<Link href={'/treatments#event-' + event.id} class="block">
						{event.effective_on ?? 'Date unknown'} · {event.kind} · {event.name} · Version {event.revision}{event.revision >
						1
							? ' (corrected)'
							: ''}
					</Link>
				{:else}
					<p>
						No treatment events in either period. <Link href="/treatments">View history</Link>
					</p>
				{/each}
			{/if}
			<h3 class="pt-2 font-semibold">Latest sync</h3>
			{#if !data.health}
				<p>Sync history unavailable.</p>
			{:else}
				{#each data.health as sync}
					<p>
						{source(sync)} · {sync.metric} · {sync.state}
						{#if delayed(sync)}
							· <strong>Delayed (24h or more)</strong>{/if}
						· {sync.last_success ? 'Last success ' + sync.last_success : 'No successful sync'}
					</p>
				{:else}
					<p>No sync history.</p>
				{/each}
			{/if}
			<Link href="/settings" class="block">Review connections</Link>
		</div></Section
	>
	<Evidence {data} {series} choose={(day, id) => (choices[day] = id)} />
</div>
