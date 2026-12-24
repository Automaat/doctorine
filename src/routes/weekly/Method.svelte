<script lang="ts">
	import { Disclosure, Link, Section } from '@smykla-skalski/sui';
	import { formatDate, formatDateTime, formatRange } from '$lib/format';
	import type { Night } from '$lib/homeAssistant';
	import { count, tr } from '$lib/i18n';
	import { measureText, metricName, sourceName } from '$lib/metrics';
	import type { TreatmentEvent } from '$lib/types';
	import type { Series, Sync } from './review';
	import { connections, syncProblem } from './words';

	let {
		days,
		series,
		events,
		health,
		nights
	}: {
		/** Both weeks, fourteen days. */
		days: string[];
		series: Series[];
		events: TreatmentEvent[] | null;
		health: Sync[] | null;
		nights: Night[] | null;
	} = $props();

	const changes = $derived(
		events?.filter(
			({ effective_on }) => !effective_on || (effective_on >= days[0] && effective_on <= days[13])
		)
	);
	const synced = $derived(connections(health ?? []));
	const late = $derived(synced.reduce((total, group) => total + group.late.length, 0));
	const excluded = $derived([...new Set(series.flatMap(({ excludedDays }) => excludedDays))]);

	function eventName(kind: TreatmentEvent['kind']) {
		const kinds: Record<TreatmentEvent['kind'], string> = {
			start: tr('początek', 'started'),
			change: tr('zmiana', 'changed'),
			stop: tr('koniec', 'stopped')
		};
		return kinds[kind] ?? kind;
	}
</script>

<Section title={tr('Jak to liczymy', 'How this works')}>
	<Disclosure summary={tr('Średnie i porównanie', 'Averages and comparison')}>
		<div class="text">
			<ul class="list">
				<li>
					{tr('Porównujemy', 'We compare')}
					{formatRange(days[7], days[13])}
					{tr('z', 'with')}
					{formatRange(days[0], days[6])}.
				</li>
				<li>
					{tr(
						'Zmiana liczy tylko pary tych samych dni tygodnia, w których są oba pomiary.',
						'The change uses only pairs of the same weekday that both have a reading.'
					)}
				</li>
				<li>
					{tr(
						'Dzień bez pomiaru zostaje pusty i nie wchodzi do średniej.',
						'A day without a reading stays empty and does not count.'
					)}
				</li>
				{#if excluded.length}
					<li>
						{tr(
							'Kroki i trening pomijają dni, które jeszcze trwają',
							'Steps and training skip days still in progress'
						)}: {excluded.map((day) => formatDate(day, 'weekday')).join(', ')}.
					</li>
				{/if}
				<li>
					{tr(
						'Sen należy do dnia pobudki. Masa ciała to ostatnie ważenie z głównego źródła. Inne wybierzesz po otwarciu dnia.',
						'Sleep belongs to the day you wake up. Weight is the last weigh-in from the main source. Open a day to choose another.'
					)}
				</li>
				<li>
					{tr(
						'Liczby pokazują, co się zmieniło, ale nie dlaczego.',
						'The numbers show what changed, not why.'
					)}
				</li>
			</ul>
			<table>
				<thead>
					<tr>
						<th scope="col">{tr('Pomiar', 'Measurement')}</th>
						<th scope="col">{tr('Dni z pomiarem', 'Days with readings')}</th>
						<th scope="col">{tr('Poprzednia średnia', 'Average before')}</th>
						<th scope="col">{tr('Pary dni', 'Paired days')}</th>
					</tr>
				</thead>
				<tbody>
					{#each series as item (item.label)}
						<tr>
							<th scope="row">{metricName(item.metric, item.definition)}</th>
							<td>{item.current.count}/{item.periodDays}</td>
							<td
								>{measureText(item.prior.value, item.unit)}
								<span class="quiet">({item.prior.count}/{item.periodDays})</span></td
							>
							<td>{item.change.count}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	</Disclosure>
	<Disclosure
		summary={tr('Zmiany w leczeniu', 'Treatment changes')}
		hint={changes
			? changes.length
				? count(changes.length, ['zmiana', 'zmiany', 'zmian'], ['change', 'changes'])
				: tr('brak w tych dwóch tygodniach', 'none in these two weeks')
			: tr('niedostępne', 'unavailable')}
	>
		<div class="text">
			{#if changes?.length}
				<ul>
					{#each changes as event (event.id)}
						<li>
							<Link href={`/treatments#event-${event.id}`}>{event.name}</Link>
							· {eventName(event.kind)} · {event.effective_on
								? formatDate(event.effective_on)
								: tr('data nieznana', 'date unknown')}
							{#if event.revision > 1}· {tr('poprawione', 'corrected')}{/if}
						</li>
					{/each}
				</ul>
			{:else if !changes}
				<p>{tr('Nie udało się wczytać historii leczenia', 'Could not load treatment history')}</p>
			{/if}
			<p><Link href="/treatments">{tr('Historia leczenia', 'Treatment history')}</Link></p>
		</div>
	</Disclosure>
	<Disclosure
		summary={tr('Źródła danych', 'Data sources')}
		hint={!health
			? tr('niedostępne', 'unavailable')
			: late
				? `${tr('nieaktualne', 'not up to date')}: ${count(late, ['pomiar', 'pomiary', 'pomiarów'], ['measurement', 'measurements'])}`
				: undefined}
	>
		<div class="text">
			{#if !health}
				<p>{tr('Nie udało się wczytać synchronizacji', 'Could not load sync history')}</p>
			{:else if !synced.length}
				<p>{tr('Żadne urządzenie nie jest połączone', 'No device is connected')}</p>
			{/if}
			{#each synced as group (group.key)}
				<div>
					<p>
						<strong>{sourceName(group.source)}</strong> · {count(
							group.count,
							['pomiar', 'pomiary', 'pomiarów'],
							['measurement', 'measurements']
						)} · {group.last
							? `${tr('ostatnio', 'last synced')} ${formatDateTime(group.last)}`
							: tr('jeszcze bez danych', 'no data yet')}
					</p>
					{#each group.late as sync (sync.metric)}
						<p class="quiet">
							{[
								metricName(sync.metric),
								syncProblem(sync),
								sync.last_success
									? `${tr('ostatnio', 'last synced')} ${formatDateTime(sync.last_success)}`
									: ''
							]
								.filter(Boolean)
								.join(' · ')}
						</p>
					{/each}
				</div>
			{/each}
			{#if !nights}
				<p>
					{tr('Nie udało się wczytać powietrza w sypialni', 'Could not load bedroom air readings')}
				</p>
			{:else if !nights.length}
				<p>
					{tr('Brak danych o powietrzu w sypialni', 'No bedroom air data')}
				</p>
			{/if}
			<p><Link href="/settings/connections">{tr('Połączenia', 'Connections')}</Link></p>
		</div>
	</Disclosure>
</Section>

<style>
	.text {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: var(--sui-space-3);
		font-size: var(--sui-font-size-meta);
	}
	.list {
		padding-inline-start: var(--sui-space-4);
		list-style: disc;
	}
	li + li {
		margin-block-start: var(--sui-space-1);
	}
	.quiet {
		color: var(--sui-text-secondary);
	}
	table {
		inline-size: 100%;
		max-inline-size: 40rem;
		font-variant-numeric: tabular-nums;
	}
	th,
	td {
		padding: var(--sui-space-1) 0 var(--sui-space-1) var(--sui-space-2);
		text-align: end;
		vertical-align: baseline;
		overflow-wrap: normal;
	}
	th:first-child {
		padding-inline-start: 0;
		text-align: start;
	}
	thead th {
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-control);
		font-weight: 600;
		line-height: 1.125rem;
		vertical-align: bottom;
	}
	tbody th {
		font-weight: 500;
	}
	tbody tr {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	@container (max-width: 20rem) {
		table {
			font-size: 0.75rem;
		}
		thead th {
			font-size: inherit;
		}
	}
</style>
