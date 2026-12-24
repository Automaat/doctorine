<script lang="ts">
	import { Button, Disclosure, EmptyState, ErrorState, Section } from '@smykla-skalski/sui';
	import { invalidateAll } from '$app/navigation';
	import { formatRange } from '$lib/format';
	import { tr } from '$lib/i18n';
	import Page from '$lib/ui/Page.svelte';
	import DayTable from './DayTable.svelte';
	import Method from './Method.svelte';
	import Next from './Next.svelte';
	import Numbers from './Numbers.svelte';
	import { reviewSeries } from './review';
	import WeeklyDigest from './WeeklyDigest.svelte';
	import WeekPicker from './WeekPicker.svelte';
	import { inReadingOrder } from './words';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
	let choices = $state<Record<string, string>>({});
	const series = $derived(
		inReadingOrder(
			reviewSeries(
				data.days,
				data.daily ?? [],
				data.samples ?? [],
				data.nights ?? [],
				choices,
				data.clock
			)
		)
	);
	const from = $derived(data.days[7]);
	const end = $derived(data.days[13]);
	const current = $derived(end === data.clock.today);
	const empty = $derived(
		!data.nights?.length &&
			series.every(({ points }) => points.every(({ value }) => value === null))
	);
	const table = $derived({
		series,
		nights: data.nights,
		today: data.clock.today,
		choose: (day: string, id: string) => (choices[day] = id)
	});
</script>

<Page
	title={tr('Tydzień', 'Weekly review')}
	description={formatRange(from, end) +
		(current ? ` · ${tr('dziś jeszcze trwa', 'today is still in progress')}` : '')}
>
	{#snippet actions()}
		<WeekPicker {end} today={data.clock.today} />
	{/snippet}

	{#if !data.daily}
		<ErrorState
			title={tr('Nie udało się wczytać pomiarów dziennych', 'Daily measurements could not load')}
			description={tr(
				'Widać tylko pojedyncze ważenia i noce',
				'Only single weigh-ins and nights are shown'
			)}
			onretry={() => invalidateAll()}
		/>
	{/if}
	{#if data.daily && empty}
		<Section title={tr('Tydzień w liczbach', 'The week in numbers')}>
			<EmptyState
				title={tr('Brak pomiarów z tych dwóch tygodni', 'No measurements in these two weeks')}
				description={tr(
					'Połącz zegarek lub telefon, a sen, kroki i tętno pojawią się tutaj',
					'Connect a watch or phone and sleep, steps and heart rate will show here'
				)}
			>
				{#snippet action()}
					<Button href="/settings/connections">{tr('Połącz urządzenie', 'Connect a device')}</Button
					>
				{/snippet}
			</EmptyState>
		</Section>
	{:else}
		<Numbers {series} health={current ? data.health : null} />
		<Section
			title={tr('Dzień po dniu', 'Day by day')}
			description={tr(
				'Otwórz dzień, aby zobaczyć wszystkie pomiary i ich źródła',
				'Open a day to see every measurement and its source'
			)}
		>
			<DayTable days={data.days.slice(7).reverse()} from={7} {...table} />
			{#if !data.samples}
				<p class="mt-3 text-sm text-secondary">
					{tr('Nie udało się wczytać innych ważeń', 'Other weigh-ins could not load')}
				</p>
			{/if}
			<div class="mt-3">
				<Disclosure
					summary={tr('Poprzednie 7 dni', 'Previous seven days')}
					hint={formatRange(data.days[0], data.days[6])}
				>
					<DayTable days={data.days.slice(0, 7).reverse()} from={0} {...table} />
				</Disclosure>
			</div>
		</Section>
	{/if}
	<Next plan={data.plan} experiments={data.experiments} {from} to={end} />
	{#if data.user}
		{#key `${data.user.id}:${end}:${data.clock.today}`}
			<WeeklyDigest account={data.user.id} {end} today={data.clock.today} />
		{/key}
	{/if}
	<Method
		days={data.days}
		{series}
		events={data.events}
		health={data.health}
		nights={data.nights}
	/>
</Page>
