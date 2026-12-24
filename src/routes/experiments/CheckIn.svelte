<script lang="ts">
	import { Button, Disclosure, Field, FormError, Section } from '@smykla-skalski/sui';
	import {
		dayOfPlan,
		experimentDays,
		groupName,
		habits,
		outcomes,
		type DiaryEntry,
		type Experiment
	} from '$lib/experiments';
	import { formatDate } from '$lib/format';
	import { tr } from '$lib/i18n';
	import Answers from './Answers.svelte';

	let {
		experiment,
		saving,
		save
	}: {
		experiment: Experiment;
		saving: boolean;
		/** Saves one day. A rejection shows its message beside the button. */
		save: (change: { date: string; entry: DiaryEntry }) => Promise<void> | void;
	} = $props();

	const plan = $derived(experiment.plan);
	const days = $derived(
		experimentDays(plan)
			.filter((d) => d.date <= experiment.last_due)
			.reverse()
	);
	let selected = $state('');
	let failure = $state('');
	const day = $derived(days.find((d) => d.date === selected) ?? days[0]);
	const entry = $derived(day && experiment.entries[day.date]);
	const secondary = $derived(plan.outcome === 'energy' ? outcomes().mood : outcomes().energy);
	const expected = $derived(plan.previous_day ? dayOfPlan(experiment.today, -1) : experiment.today);
	const steps = Array.from({ length: 10 }, (_, i) => String(i + 1));

	function dayName(date: string) {
		const text = formatDate(date, 'weekday');
		if (date === experiment.today) return `${tr('dziś', 'today')}, ${text}`;
		if (date === dayOfPlan(experiment.today, -1)) return `${tr('wczoraj', 'yesterday')}, ${text}`;
		return text;
	}

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		const data = new FormData(event.currentTarget as HTMLFormElement);
		failure = '';
		try {
			await save({
				date: day.date,
				entry: {
					score: Number(data.get('score')),
					adhered: data.get('adhered') === 'yes',
					confounder: String(data.get('confounder') ?? '').trim(),
					secondary: data.get('secondary') ? Number(data.get('secondary')) : null
				}
			});
		} catch (error) {
			failure = error instanceof Error ? error.message : String(error);
		}
	}
</script>

{#if day}
	<Section
		title={day.date === expected
			? tr('Dzisiejszy wpis', 'Today’s check-in')
			: tr('Wcześniejszy wpis', 'Earlier check-in')}
		description={`${tr('Dotyczy', 'For')}: ${dayName(day.date)} · ${groupName(day.group)}`}
	>
		{#key day.date + '-' + experiment.version}
			<form onsubmit={submit}>
				<Answers
					legend={`${outcomes()[plan.outcome]}, ${tr('od 1 do 10', 'from 1 to 10')}`}
					hint={plan.outcome === 'energy'
						? tr(
								'Oceń, zanim spojrzysz na wynik snu w zegarku',
								'Rate it before you look at your watch’s sleep score'
							)
						: undefined}
					name="score"
					options={steps.map((value) => ({ value, label: value }))}
					checked={entry && String(entry.score)}
					ends={[tr('bardzo słabo', 'very low'), tr('świetnie', 'great')]}
				/>
				<Answers
					legend={day.group === 'A'
						? tr(
								'Czy to był zwykły dzień, bez nowego nawyku?',
								'Was it a usual day, without the new habit?'
							)
						: tr('Czy nawyk się udał?', 'Did you manage the habit?')}
					hint={day.group === 'A' ? undefined : habits()[plan.habit]}
					name="adhered"
					options={[
						{ value: 'yes', label: tr('Tak', 'Yes') },
						{ value: 'no', label: tr('Nie', 'No') }
					]}
					checked={entry && (entry.adhered ? 'yes' : 'no')}
				/>
				<Disclosure
					summary={tr('Dodaj szczegóły', 'Add details')}
					hint={tr('opcjonalnie', 'optional')}
					open={!!entry?.confounder || !!entry?.secondary}
				>
					<div class="details">
						<Field
							label={tr('Coś nietypowego tego dnia?', 'Anything unusual that day?')}
							hint={tr(
								'Wynik pokażemy też bez takich dni',
								'We also show the result without such days'
							)}
							name="confounder"
							placeholder={tr('Podróż, duży stres…', 'Travel, unusual stress…')}
							maxlength={160}
							value={entry?.confounder ?? ''}
							autocomplete="off"
						/>
						<label class="field-label"
							><span>{secondary}, {tr('od 1 do 10', 'from 1 to 10')}</span>
							<select class="native-field" name="secondary" value={String(entry?.secondary ?? '')}>
								<option value="">{tr('Bez oceny', 'No rating')}</option>
								{#each steps as step (step)}<option value={step}>{step}</option>{/each}
							</select>
						</label>
					</div>
				</Disclosure>
				{#if failure}<FormError message={failure} />{/if}
				<div>
					<Button type="submit" loading={saving} tone={entry ? 'default' : 'signal'}
						>{entry
							? tr('Popraw wpis', 'Update check-in')
							: tr('Zapisz wpis', 'Save check-in')}</Button
					>
				</div>
			</form>
		{/key}
		{#if days.length > 1}
			<label class="field-label other">
				<span>{tr('Dzień wpisu', 'Day of the entry')}</span>
				<select
					class="native-field"
					value={day.date}
					onchange={(event) => {
						failure = '';
						selected = event.currentTarget.value;
					}}
					disabled={saving}
				>
					{#each days as d (d.date)}
						<option value={d.date}
							>{dayName(d.date)} · {experiment.entries[d.date]
								? tr('zapisano', 'saved')
								: tr('brak wpisu', 'no entry')}</option
						>
					{/each}
				</select>
			</label>
		{/if}
	</Section>
{:else}
	<Section title={tr('Pierwszy wpis jutro rano', 'First check-in tomorrow morning')}>
		<p class="text-secondary">
			{tr(
				'Oceń wtedy dzisiejszy dzień. Dziś niczego nie musisz zapisywać.',
				'You will rate today then. There is nothing to record today.'
			)}
		</p>
	</Section>
{/if}

<style>
	form {
		display: grid;
		gap: var(--sui-space-5);
	}
	.details {
		display: grid;
		gap: var(--sui-space-4);
		max-inline-size: 26rem;
		padding-block-start: var(--sui-space-2);
	}
	.other {
		max-inline-size: 22rem;
		margin-block-start: var(--sui-space-6);
	}
</style>
