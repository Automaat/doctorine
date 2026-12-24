<script lang="ts">
	import { Disclosure, Section, VisuallyHidden } from '@smykla-skalski/sui';
	import type { Snippet } from 'svelte';
	import {
		dayNumber,
		experimentDays,
		flagged,
		groupName,
		outcomes,
		phase,
		type Experiment
	} from '$lib/experiments';
	import { formatDate, formatRange, missing } from '$lib/format';
	import { tr } from '$lib/i18n';
	import { weekdayLetters } from '../weekly/words';

	let { experiment, children }: { experiment: Experiment; children?: Snippet } = $props();

	const plan = $derived(experiment.plan);
	const days = $derived(experimentDays(plan));
	const due = $derived(
		days.filter(
			({ date }) =>
				date <= experiment.last_due && (!experiment.stopped_on || date <= experiment.stopped_on)
		)
	);
	const saved = $derived(due.filter(({ date }) => experiment.entries[date]).length);
	const running = $derived(phase(experiment) === 'running');
	const weeks = $derived([0, 1, 2, 3].map((week) => days.slice(week * 7, week * 7 + 7)));
	const marked = $derived(Object.values(experiment.entries).some(flagged));
	const secondary = $derived(plan.outcome === 'energy' ? outcomes().mood : outcomes().energy);

	const summary = $derived(
		[
			running
				? `${tr('Dzień', 'Day')} ${dayNumber(experiment)} ${tr('z', 'of')} 28`
				: formatRange(plan.start_on, experiment.stopped_on || experiment.end_on),
			`${tr('wpisy', 'entries')} ${saved} ${tr('z', 'of')} ${due.length}`,
			running ? `${tr('koniec', 'ends')} ${formatDate(experiment.end_on)}` : ''
		]
			.filter(Boolean)
			.join(' · ')
	);
</script>

<Section title={tr('Postęp', 'Progress')} description={summary}>
	<table>
		<thead>
			<tr>
				<th scope="col"><VisuallyHidden>{tr('Tydzień', 'Week')}</VisuallyHidden></th>
				{#each weeks[0] as { date } (date)}<th scope="col">{weekdayLetters(date)}</th>{/each}
			</tr>
		</thead>
		<tbody>
			{#each weeks as week, i (week[0].date)}
				<tr class={{ change: week[0].group === 'B' }}>
					<th scope="row">
						{tr('Tydzień', 'Week')}
						{i + 1}
						<span class="kind"
							>{week[0].group === 'A'
								? tr('jak zwykle', 'as usual')
								: tr('ze zmianą', 'new habit')}</span
						>
					</th>
					{#each week as { date } (date)}
						{const entry = $derived(experiment.entries[date])}
						{const past = $derived(due.some((d) => d.date === date))}
						<td>
							<span
								class={[
									'cell',
									{
										saved: entry,
										flagged: entry && flagged(entry),
										today: running && date === experiment.today
									}
								]}
								title={formatDate(date, 'weekday')}
								><VisuallyHidden>{formatDate(date, 'weekday')}:</VisuallyHidden>{entry
									? entry.score
									: past
										? missing
										: ''}</span
							>
						</td>
					{/each}
				</tr>
			{/each}
		</tbody>
	</table>
	{#if marked}
		<p class="mt-2 text-sm text-secondary">
			{tr(
				'Przerywana ramka: plan się nie udał albo coś przeszkodziło',
				'Dashed frame: the plan was missed or something got in the way'
			)}
		</p>
	{/if}
	<div class="mt-3">
		<Disclosure
			summary={tr('Wszystkie wpisy', 'All entries')}
			hint={`${Object.keys(experiment.entries).length} ${tr('z', 'of')} 28`}
		>
			<ul class="diary" role="list">
				{#each due.toReversed() as { date, group } (date)}
					{const entry = $derived(experiment.entries[date])}
					<li>
						<strong>{formatDate(date, 'weekday')}</strong> · {groupName(group)} ·
						{#if entry}
							{outcomes()[plan.outcome]}
							{entry.score}
							{#if entry.secondary}· {secondary} {entry.secondary}{/if}
							· {entry.adhered ? tr('udało się', 'followed') : tr('nie udało się', 'missed')}
							{#if entry.confounder}· {entry.confounder}{/if}
						{:else}
							{tr('brak wpisu', 'no entry')}
						{/if}
					</li>
				{:else}
					<li>{tr('Nie ma jeszcze wpisów', 'No entries yet')}</li>
				{/each}
			</ul>
		</Disclosure>
	</div>
	{@render children?.()}
</Section>

<style>
	table {
		inline-size: 100%;
		max-inline-size: 42rem;
		table-layout: fixed;
		font-variant-numeric: tabular-nums;
	}
	thead th {
		color: var(--sui-text-secondary);
		font-size: 0.75rem;
		font-weight: 400;
		line-height: 1rem;
		text-align: center;
	}
	th:first-child {
		inline-size: 9rem;
	}
	tbody th {
		font-size: var(--sui-font-size-meta);
		font-weight: 600;
		line-height: 1.25rem;
		text-align: start;
	}
	.kind {
		display: block;
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-control);
		font-weight: 400;
	}
	td {
		padding: 0.25rem 0.1875rem;
	}
	.cell {
		display: grid;
		place-items: center;
		block-size: 2.5rem;
		border: var(--sui-stroke) solid var(--sui-border-subtle);
		border-radius: var(--sui-radius-control);
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-meta);
	}
	.saved {
		border-color: transparent;
		background: var(--sui-neutral-tint);
		color: var(--sui-text-primary);
		font-weight: 600;
	}
	.change .saved {
		background: var(--sui-brand-action-tint);
	}
	.saved.flagged {
		border: var(--sui-stroke) dashed var(--sui-border-strong);
	}
	.today {
		outline: 2px solid var(--sui-brand-action);
	}
	.diary {
		display: grid;
		gap: var(--sui-space-2);
		font-size: var(--sui-font-size-meta);
	}
	@media (max-width: 47.9375rem) {
		th:first-child {
			inline-size: 5.75rem;
		}
		td {
			padding-inline: 0.125rem;
		}
	}
</style>
