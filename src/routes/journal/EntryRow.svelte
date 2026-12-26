<script lang="ts">
	import {
		ActionMenu,
		FactLine,
		FactList,
		Link,
		Pill,
		type ActionMenuItem
	} from '@smykla-skalski/sui';
	import { formatDate, formatMinutes } from '$lib/format';
	import { tr } from '$lib/i18n';
	import { sourceName } from '$lib/metrics';
	import {
		morningSummary,
		observationQuestions,
		amountText,
		attempts,
		entryScores,
		entryTitle,
		minutes,
		offsetOf,
		type Entry
	} from './journal';
	import { eveningDetails } from './evening';
	import Score from './Score.svelte';

	let {
		entry,
		groupIndex,
		previous,
		version = false,
		blocked,
		correct,
		withdraw
	}: {
		entry: Entry;
		groupIndex?: number;
		previous?: Entry;
		/** Names the version, for the history of a day. */
		version?: boolean;
		/** Why this entry cannot be corrected right now. */
		blocked?: string;
		correct?: (entry: Entry) => void;
		withdraw?: (entry: Entry) => void;
	} = $props();

	let detailed = $state(false);
	const clock = $derived(entry.observed_at?.slice(11, 16) ?? '');
	const title = $derived(entryTitle(entry));
	const scores = $derived(entryScores(entry));
	const options = $derived(
		groupIndex === undefined
			? title
			: `${title}, ${scores.map(([name]) => name).join(', ')}, #${groupIndex + 1}`
	);
	const lasted = $derived(entry.kind === 'context' ? undefined : minutes(entry));
	const ends = $derived.by(() => {
		if (!entry.ended_at) return '';
		const time = entry.ended_at.slice(11, 16);
		if (entry.ended_at.slice(0, 10) === entry.observed_at.slice(0, 10)) return time;
		return `${formatDate(entry.ended_at, 'day')}, ${time}`;
	});
	const questions = $derived(observationQuestions());
	const answers = $derived(
		(Object.keys(questions) as (keyof typeof questions)[])
			.filter((key) => entry[key] !== undefined)
			.map((key) => questions[key] + ' ' + (entry[key] ? tr('Tak', 'Yes') : tr('Nie', 'No')))
	);
	const facts = $derived(
		[
			amountText(entry),
			...answers,
			lasted === undefined
				? ''
				: lasted < 1
					? tr('poniżej minuty', 'under a minute')
					: formatMinutes(lasted),
			ends && `${tr('do', 'until')} ${ends}`,
			entry.activity ?? '',
			entry.activity_attempt ? attempts()[entry.activity_attempt] : '',
			entry.source === 'doctorine' ? '' : sourceName(entry.source)
		].filter(Boolean)
	);
	const provenance = $derived(
		entry.provenance === 'routine'
			? tr('codzienna ocena', 'daily check-in')
			: entry.provenance === 'spontaneous'
				? tr('wpis w dowolnej chwili', 'entry at any moment')
				: tr('nieznany', 'unknown')
	);
	const items = $derived.by(() => {
		const own = ['doctorine', 'device'].includes(entry.source);
		const list: ActionMenuItem[] = [];
		if (correct && own && entry.kind !== 'context')
			list.push({
				label: tr('Popraw', 'Correct'),
				icon: 'editor',
				disabled: !!blocked,
				description: blocked,
				onselect: () => correct(entry)
			});
		list.push({
			label: detailed ? tr('Ukryj szczegóły', 'Hide details') : tr('Szczegóły', 'Details'),
			icon: 'info',
			onselect: () => (detailed = !detailed)
		});
		if (withdraw && (own || entry.source === 'telegram'))
			list.push(
				{ separator: true },
				{
					label: tr('Wycofaj', 'Withdraw'),
					icon: 'trash',
					tone: 'stop',
					onselect: () => withdraw(entry)
				}
			);
		return list;
	});
</script>

<!--
@component
One moment of a day: when it was, what it was and how it was rated. Everything rarer waits in the
menu at the row's end.
-->
<div class={['entry', { grouped: groupIndex !== undefined }]}>
	<span class="time">{previous?.observed_at.slice(11, 16) === clock ? '' : clock}</span>
	<div class="body">
		{#if !groupIndex}
			<div class="head">
				{#if entry.withdrawn}
					<p>{tr('Wpis wycofany', 'Entry withdrawn')}</p>
				{:else}
					<h3>{title}</h3>
				{/if}
				{#if version}<Pill>{tr('wersja', 'version')} {entry.revision}</Pill>{/if}
				{#if facts.length}
					<FactLine class="text-sm text-secondary">
						{#each facts as fact, index (index)}<span>{fact}</span>{/each}
					</FactLine>
				{/if}
				{#if entry.kind === 'context' && !entry.withdrawn}
					<Link href={`/journal/timeline?from=${entry.day ?? entry.observed_at.slice(0, 10)}`}
						>{tr('Zobacz okres', 'Open period')}</Link
					>
				{/if}
			</div>
		{/if}
		{#if scores.length}
			<ul class="scores" role="list">
				{#each scores as [label, value] (label)}<li><Score {label} {value} /></li>{/each}
			</ul>
		{/if}
		{#if entry.morning}
			<p class="text-sm text-secondary">{morningSummary(entry.morning).join(' · ')}</p>
		{/if}
		{#if entry.evening}
			{#if entry.evening.emotions?.length}<p>
					{eveningDetails({ emotions: entry.evening.emotions }).join(' · ')}
				</p>{/if}
			{#if detailed}
				{#if entry.evening.signals?.length}<p>
						{tr('Co się wyróżniało?', 'What stood out?')}
						{eveningDetails({ signals: entry.evening.signals }).join(', ')}
					</p>{/if}
				{#if entry.evening.influences?.length}<p>
						{tr('Co miało wpływ?', 'What had an impact?')}
						{eveningDetails({ influences: entry.evening.influences }).join(', ')}
					</p>{/if}
				{#if entry.evening.note}<p class="wrap-anywhere">{entry.evening.note}</p>{/if}
			{:else if entry.evening.note || entry.evening.signals?.length || entry.evening.influences?.length}
				<button type="button" class="text-start underline" onclick={() => (detailed = true)}
					>{tr('Pokaż szczegóły', 'Show details')}</button
				>
			{/if}
		{/if}
		{#if detailed}
			<FactList
				facts={[
					{ label: tr('Źródło', 'Source'), value: sourceName(entry.source) },
					{ label: tr('Rodzaj', 'Type'), value: provenance },
					{
						label: tr('Strefa czasowa', 'Time zone'),
						value: entry.timezone ?? `UTC${offsetOf(entry.observed_at)}`
					},
					{ label: tr('Wersja', 'Version'), value: String(entry.revision) }
				]}
			/>
		{/if}
	</div>
	{#if !version}
		<ActionMenu
			icon="more"
			align="end"
			label={`${tr('Opcje wpisu', 'Entry options')}: ${options}, ${clock}`}
			{items}
		/>
	{/if}
</div>

<style>
	.entry {
		display: grid;
		grid-template-columns: 3.5rem minmax(0, 1fr) auto;
		gap: 0 var(--sui-space-3);
	}
	.entry + :global(.entry) {
		margin-block-start: var(--sui-space-1);
	}
	.grouped {
		align-items: center;
	}
	.grouped:first-child .time {
		align-self: start;
	}
	.grouped .scores {
		min-block-size: var(--sui-control-height, 2.5rem);
		align-items: center;
	}
	.time {
		color: var(--sui-text-secondary);
		font-variant-numeric: tabular-nums;
	}
	.body {
		display: grid;
		gap: var(--sui-space-3);
		min-inline-size: 0;
	}
	.head {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: var(--sui-space-1) var(--sui-space-3);
	}
	h3 {
		font-weight: 600;
	}
	.scores {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(100%, 17rem), 1fr));
		gap: var(--sui-space-2) var(--sui-space-8);
	}
	.scores > li {
		container-type: inline-size;
	}
	@media (max-width: 47.9375rem) {
		.entry {
			grid-template-columns: 2.75rem minmax(0, 1fr) auto;
			gap: 0 var(--sui-space-2);
		}
	}
	@media (max-width: 22.5rem) {
		.entry:not(.grouped) .scores {
			margin-inline-start: calc(-2.75rem - var(--sui-space-2));
		}
	}
</style>
