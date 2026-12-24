<script lang="ts">
	import { Disclosure, Section } from '@smykla-skalski/sui';
	import {
		formatScore,
		groupMean,
		outcomes,
		phase,
		verdict,
		type Experiment
	} from '$lib/experiments';
	import { formatDate, formatDelta, formatNumber, missing } from '$lib/format';
	import { tr } from '$lib/i18n';

	let { experiment }: { experiment: Experiment } = $props();
	const plan = $derived(experiment.plan);
	const rows = $derived([experiment.all, experiment.unflagged]);
	const running = $derived(phase(experiment) === 'running');

	const caveat = $derived(
		tr(
			'To opis Twoich ocen, nie dowód przyczyny ani diagnoza.',
			'This describes your ratings. It is not proof of a cause or a diagnosis.'
		)
	);
	const digits = { minimumFractionDigits: 1, maximumFractionDigits: 1 };
	const score = (value: number | null) => (value === null ? missing : formatNumber(value, digits));
	const points = (value: number | null) =>
		value === null ? missing : `${formatDelta(value, digits)} ${tr('pkt', 'pts')}`;
</script>

<Section
	title={tr('Wynik', 'Result')}
	description={running
		? undefined
		: `${outcomes()[plan.outcome]}, ${tr('średnia ocena od 1 do 10', 'average rating from 1 to 10')}. ${tr('Twój próg poprawy', 'Your threshold')}: +${formatNumber(plan.threshold)} ${tr('pkt', 'pts')}`}
>
	{#if running}
		<p>
			{tr('Porównanie pokażemy po', 'The comparison comes after')}
			{formatDate(experiment.end_on)}. {tr(
				'Każdy tydzień potrzebuje co najmniej 5 wpisów.',
				'Each week needs at least 5 entries.'
			)}
		</p>
	{:else}
		<p class="verdict">{verdict(experiment.all)}</p>
		{#if experiment.all.difference === null}
			<p class="mt-1">
				{tr(
					'Porównanie wymaga wpisów i ze zwykłych dni, i z dni ze zmianą.',
					'A comparison needs entries from both usual days and days with the change.'
				)}
			</p>
		{:else}
			<dl>
				<div>
					<dt>{tr('Zwykłe dni', 'Usual days')}</dt>
					<dd>{score(groupMean(experiment.all, plan.order, 'A'))}</dd>
				</div>
				<div>
					<dt>{tr('Dni ze zmianą', 'Days with the change')}</dt>
					<dd>{score(groupMean(experiment.all, plan.order, 'B'))}</dd>
				</div>
				<div>
					<dt>{tr('Różnica', 'Difference')}</dt>
					<dd>{points(experiment.all.difference)}</dd>
				</div>
			</dl>
			<p class="text-sm text-secondary">
				{tr(
					'Bez dni, w których plan się nie udał albo coś przeszkodziło',
					'Without the days when the plan was missed or something got in the way'
				)}:
				{points(experiment.unflagged.difference)}.
				{#if verdict(experiment.unflagged) !== verdict(experiment.all)}{verdict(
						experiment.unflagged
					)}{/if}
			</p>
		{/if}
		<p class="mt-2 text-sm text-secondary">{caveat}</p>
	{/if}
	<div class="mt-3">
		<Disclosure
			summary={running
				? tr('Liczby do tej pory', 'Numbers so far')
				: tr('Liczby tydzień po tygodniu', 'Numbers week by week')}
		>
			<div class="numbers">
				<table>
					<thead>
						<tr>
							<th scope="col">{tr('Tydzień', 'Week')}</th>
							<th scope="col">{tr('Wszystkie dni', 'All days')}</th>
							<th scope="col">{tr('Bez trudnych dni', 'Without hard days')}</th>
						</tr>
					</thead>
					<tbody>
						{#each plan.order.split('') as group, i (i)}
							<tr>
								<th scope="row"
									>{i + 1}, {group === 'A'
										? tr('jak zwykle', 'as usual')
										: tr('ze zmianą', 'new habit')}</th
								>
								{#each rows as row, side (side)}
									<td
										>{formatScore(row.weeks[i].mean)}
										<span class="quiet">({row.weeks[i].count})</span></td
									>
								{/each}
							</tr>
						{/each}
						<tr class="total">
							<th scope="row">{tr('Różnica', 'Difference')}</th>
							{#each rows as row, side (side)}<td>{formatScore(row.difference)}</td>{/each}
						</tr>
					</tbody>
				</table>
				<p class="quiet">
					{tr(
						'Średnia ocena, w nawiasie liczba dni. Różnica to średnia ze wszystkich dni ze zmianą minus średnia ze zwykłych dni. Dzień bez wpisu się nie liczy. Trudny dzień to taki, w którym plan się nie udał albo coś przeszkodziło.',
						'The average rating, with the number of days in brackets. The difference is the average of all days with the change minus the average of usual days. A day without an entry does not count. A hard day is one when the plan was missed or something got in the way.'
					)}
					{#if running}{caveat}{/if}
				</p>
			</div>
		</Disclosure>
	</div>
</Section>

<style>
	.verdict {
		font-size: 1.0625rem;
		font-weight: 600;
	}
	dl {
		display: flex;
		flex-wrap: wrap;
		gap: var(--sui-space-3) var(--sui-space-8);
		margin-block: var(--sui-space-3);
	}
	dt {
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-control);
	}
	dd {
		font-size: 1.625rem;
		font-weight: 700;
		line-height: 2rem;
		letter-spacing: -0.015em;
		font-variant-numeric: tabular-nums;
	}
	.numbers {
		display: grid;
		gap: var(--sui-space-3);
		max-inline-size: 42rem;
		font-size: var(--sui-font-size-meta);
	}
	table {
		inline-size: 100%;
		font-variant-numeric: tabular-nums;
	}
	th,
	td {
		padding: var(--sui-space-2) 0 var(--sui-space-2) var(--sui-space-2);
		text-align: end;
		vertical-align: baseline;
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
	.total > * {
		font-weight: 700;
	}
	.quiet {
		color: var(--sui-text-secondary);
	}
</style>
