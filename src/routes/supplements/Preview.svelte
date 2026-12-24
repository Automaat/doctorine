<script lang="ts">
	import { onMount } from 'svelte';
	import { ErrorState } from '@smykla-skalski/sui';
	import { formatDate } from '$lib/format';
	import { localeTag, tr } from '$lib/i18n';
	import { localDate, type Day } from '$lib/supplements';
	import DayPlan from './DayPlan.svelte';
	import { readDays } from './preview';

	let from = $state('');
	let index = $state(0);
	let today = $state('');
	let days = $state<Day[]>([]);
	let error = $state(false);
	let attempt = $state(0);
	const current = $derived(days[index]);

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
		if (from) return read(from, attempt);
	});

	/** `attempt` only makes a retry a new read. */
	function read(start: string, _attempt: number) {
		return readDays(start, (result) => {
			days = result ?? [];
			error = !result;
		});
	}

	function dayName(date: string, i: number) {
		if (from === today && i === 0) return tr('Dziś', 'Today');
		if (from === today && i === 1) return tr('Jutro', 'Tomorrow');
		return new Intl.DateTimeFormat(localeTag(), { weekday: 'short', timeZone: 'UTC' }).format(
			new Date(`${date}T00:00:00Z`)
		);
	}
</script>

<div class="grid gap-5">
	{#if days.length}
		<div role="group" aria-label={tr('Wybierz dzień', 'Choose a day')} class="days">
			{#each days as day, i (day.date)}
				<button type="button" aria-pressed={i === index} onclick={() => (index = i)}>
					<span class="font-semibold">{dayName(day.date, i)}</span>
					<span>{formatDate(day.date, 'day')}</span>
				</button>
			{/each}
		</div>
	{/if}
	<div class="flex flex-wrap items-end justify-between gap-4">
		<h3 class="font-semibold">{current ? formatDate(current.date) : ''}</h3>
		<label class="field-label"
			><span>{tr('Zacznij od', 'Start from')}</span>
			<input class="native-field" type="date" bind:value={from} onchange={() => (index = 0)} />
		</label>
	</div>
	{#if error}
		<ErrorState
			title={tr('Nie udało się wczytać planu', 'The schedule could not load')}
			description={tr(
				'Sprawdź połączenie i spróbuj ponownie',
				'Check your connection and try again'
			)}
			onretry={() => (attempt += 1)}
		/>
	{:else if current}
		<div><DayPlan day={current} /></div>
	{:else if from}
		<p class="text-secondary">{tr('Wczytuję plan…', 'Loading schedule…')}</p>
	{/if}
</div>

<style>
	.days {
		display: grid;
		grid-template-columns: repeat(7, minmax(0, 1fr));
		gap: var(--sui-space-1);
	}
	.days button {
		display: grid;
		justify-items: center;
		padding: var(--sui-space-2) var(--sui-space-1);
		border: var(--sui-stroke) solid var(--sui-border-subtle);
		border-radius: var(--sui-radius-control);
		background: var(--sui-surface-base);
		color: var(--sui-text-primary);
		cursor: pointer;
		font-size: var(--sui-font-size-control);
	}
	.days button[aria-pressed='true'] {
		border-color: var(--sui-brand-action);
		background: var(--sui-brand-action);
		color: var(--sui-on-brand-action);
	}
	.days button:focus-visible {
		outline: var(--sui-focus-ring-width) solid var(--sui-focus);
		outline-offset: var(--sui-focus-ring-offset);
	}
	@media (hover: hover) {
		.days button:hover:not([aria-pressed='true']) {
			border-color: var(--sui-control-border-hover);
		}
	}
	@media (max-width: 47.9375rem) {
		.days {
			grid-template-columns: repeat(auto-fit, minmax(5.25rem, 1fr));
		}
	}
</style>
