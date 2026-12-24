<script lang="ts">
	import { untrack, onMount } from 'svelte';
	import { Button, Disclosure, FormError } from '@smykla-skalski/sui';
	import { api, ApiError } from '$lib/apiClient';
	import { tr } from '$lib/i18n';
	import { localTime, type Entry } from './journal';
	import { extraScales, options } from './evening';
	import Rating from './Rating.svelte';

	let {
		account,
		day,
		clientID,
		existing
	}: { account: number; day: string; clientID: string; existing?: Entry } = $props();
	const seed = untrack(() => existing);
	let scores = $state<Record<string, number | undefined>>({ ...seed?.scores });
	let emotions = $state([...(seed?.evening?.emotions ?? [])]);
	let signals = $state([...(seed?.evening?.signals ?? [])]);
	let influences = $state([...(seed?.evening?.influences ?? [])]);
	let note = $state(seed?.evening?.note ?? '');
	let revision = $state(seed?.revision ?? 0);
	let detailsOpen = $state(
		!!(
			seed?.evening?.signals?.length ||
			seed?.evening?.influences?.length ||
			seed?.evening?.note ||
			Object.keys(extraScales()).some((field) => seed?.scores?.[field])
		)
	);
	let observed = $state(seed?.observed_at);
	let historical = $state(false);
	let clock = $state('20:30');
	let busy = $state(false);
	let saved = $state(false);
	let problem = $state('');
	let conflict = $state(false);
	const choices = $derived(options());
	const extra = $derived(extraScales());
	const answered = $derived(
		!!(
			emotions.length ||
			signals.length ||
			influences.length ||
			note.trim() ||
			Object.values(scores).some(Boolean)
		)
	);
	onMount(() => {
		historical = day !== localTime(new Date()).slice(0, 10);
	});

	function toggle(items: string[], key: string) {
		return items.includes(key) ? items.filter((item) => item !== key) : [...items, key];
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (!answered || busy || saved || conflict) return;
		problem = '';
		const now = new Date();
		const late = localTime(now).slice(0, 10) !== day;
		if (!observed && late && !historical) {
			historical = true;
			problem = tr(
				'Zmieniła się data. Sprawdź godzinę podsumowania i zapisz ponownie.',
				'The date changed. Check the time and save again.'
			);
			return;
		}
		const time = observed ?? localTime(late ? new Date(day + 'T' + clock) : now);
		if (!time.startsWith(day + 'T') || (late && !observed && time.slice(11, 16) !== clock)) {
			problem = tr('Sprawdź godzinę dla tego dnia.', 'Check the time for this day.');
			return;
		}
		const entry: Entry = {
			source: 'doctorine',
			kind: 'evening',
			provenance: 'routine',
			client_id: clientID,
			revision: revision + 1,
			observed_at: time,
			scores: Object.fromEntries(
				Object.entries(scores).filter((pair): pair is [string, number] => pair[1] !== undefined)
			),
			evening: {
				emotions: emotions.length ? emotions : undefined,
				signals: signals.length ? signals : undefined,
				influences: influences.length ? influences : undefined,
				note: note.trim() || undefined
			}
		};
		busy = true;
		try {
			await api.post('/api/journal', { account_id: account, entry });
			observed = time;
			revision = entry.revision;
			saved = true;
		} catch (err) {
			conflict = err instanceof ApiError && err.status === 409;
			problem = conflict
				? tr(
						'Wpis już się zmienił. Wczytaj zapisaną wersję przed kolejną zmianą.',
						'This entry has changed. Reload the saved version before editing again.'
					)
				: tr(
						'Brak potwierdzenia zapisu. Sprawdź dziennik i zgodę przed ponowieniem.',
						'Save not confirmed. Check your journal and consent before retrying.'
					);
		} finally {
			busy = false;
		}
	}
</script>

{#if saved}
	<div class="summary" role="status">
		<h2>{tr('Podsumowanie zapisane', 'Summary saved')}</h2>
		<p>
			{tr(
				'Możesz wrócić do tego dnia i uzupełnić odpowiedzi.',
				'You can come back to this day and add more answers.'
			)}
		</p>
		<div class="flex flex-wrap gap-3">
			<Button onclick={() => (saved = false)}>{tr('Edytuj', 'Edit')}</Button>
			<Button href="/journal" tone="signal">{tr('Dziennik', 'Journal')}</Button>
		</div>
	</div>
{:else}
	<form method="POST" autocomplete="off" class="summary" onsubmit={save}>
		<p class="text-secondary">
			{revision
				? tr('Edytujesz zapisane podsumowanie.', 'Editing your saved summary.')
				: tr(
						'Odpowiedz tylko na wybrane pytania. Wystarczy jedna odpowiedź.',
						'Answer any questions you like. One answer is enough.'
					)}
		</p>
		<fieldset disabled={busy} class="stack">
			{#if historical && !observed}
				<label class="field-label"
					>{tr(
						'Godzina podsumowania dla wybranego dnia',
						'Summary time for the selected day'
					)}<input class="native-field" type="time" bind:value={clock} /></label
				>
			{/if}
			<Rating
				field="day_rating"
				label={tr('Jak oceniasz cały dzień?', 'How was your day overall?')}
				bind:value={scores.day_rating}
			/>
			<fieldset>
				<legend>{tr('Jakie emocje dominowały?', 'Which feelings stood out?')}</legend>
				<p class="text-secondary text-sm mb-3">
					{tr('Wybierz do dwóch', 'Choose up to two')} · {emotions.length}/2
				</p>
				<div class="chips">
					{#each Object.entries(choices.emotions) as [key, label]}
						<button
							type="button"
							aria-pressed={emotions.includes(key)}
							disabled={emotions.length >= 2 && !emotions.includes(key)}
							onclick={() => (emotions = toggle(emotions, key))}>{label}</button
						>
					{/each}
				</div>
			</fieldset>
			<div class="ratings">
				<Rating
					field="mood"
					label={tr('Nastrój wieczorem', 'Evening mood')}
					bind:value={scores.mood}
				/>
				<Rating
					field="energy"
					label={tr('Energia wieczorem', 'Evening energy')}
					bind:value={scores.energy}
				/>
				<Rating
					field="initiation_difficulty"
					label={tr('Trudność z rozpoczęciem działania', 'Difficulty getting started')}
					bind:value={scores.initiation_difficulty}
				/>
				<Rating
					field="pleasure"
					label={tr('Przyjemność w ciągu dnia', 'Enjoyment during the day')}
					bind:value={scores.pleasure}
				/>
				<Rating field="overload" bind:value={scores.overload} />
			</div>
			<Disclosure bind:open={detailsOpen} summary={tr('Więcej szczegółów', 'More details')}>
				<div class="stack pt-4">
					<div class="ratings">
						{#each Object.entries(extra) as [field, label]}
							<Rating {field} {label} bind:value={scores[field]} />
						{/each}
					</div>
					<fieldset>
						<legend>{tr('Czy coś się dziś wyróżniało?', 'Did anything stand out today?')}</legend>
						<div class="chips">
							{#each Object.entries(choices.signals) as [key, label]}
								<button
									type="button"
									aria-pressed={signals.includes(key)}
									onclick={() =>
										(signals =
											key === 'none'
												? signals.includes(key)
													? []
													: [key]
												: toggle(
														signals.filter((x) => x !== 'none'),
														key
													))}>{label}</button
								>
							{/each}
						</div>
					</fieldset>
					<fieldset>
						<legend>{tr('Co wpłynęło na Twój dzień?', 'What affected your day?')}</legend>
						<div class="chips">
							{#each Object.entries(choices.influences) as [key, label]}
								<button
									type="button"
									aria-pressed={influences.includes(key)}
									onclick={() => (influences = toggle(influences, key))}>{label}</button
								>
							{/each}
						</div>
					</fieldset>
					<label class="field-label"
						>{tr('Twój dzień w jednym zdaniu', 'Your day in one sentence')}
						<input
							class="native-field"
							type="text"
							maxlength="280"
							autocomplete="off"
							bind:value={note}
						/>
					</label>
				</div>
			</Disclosure>
		</fieldset>
		<FormError message={problem} />
		{#if problem}<a class="underline" data-sveltekit-reload href={'/journal/evening/' + day}
				>{tr('Wczytaj zapisaną wersję', 'Reload saved version')}</a
			>{/if}
		<div class="flex flex-wrap gap-3">
			<Button
				type="submit"
				tone="signal"
				loading={busy}
				disabled={!answered || busy || conflict || (!observed && historical && !clock)}
				>{revision
					? tr('Zapisz zmiany', 'Save changes')
					: tr('Zapisz podsumowanie', 'Save summary')}</Button
			>
			<Button href="/journal" tone="ghost" disabled={busy}
				>{tr('Wróć bez zapisu', 'Leave without saving')}</Button
			>
		</div>
	</form>
{/if}

<style>
	.summary,
	.stack,
	.ratings {
		display: grid;
		min-width: 0;
		gap: var(--sui-space-6);
	}
	.summary {
		max-width: 48rem;
		margin-block: var(--sui-space-5);
	}
	.ratings {
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 18rem), 1fr));
		column-gap: var(--sui-space-8);
	}
	fieldset {
		min-width: 0;
	}
	legend,
	h2 {
		font-weight: 600;
		margin-block-end: var(--sui-space-2);
	}
	.chips {
		display: flex;
		flex-wrap: wrap;
		gap: var(--sui-space-2);
	}
	.chips button {
		font: inherit;
		min-height: 44px;
		padding: 0.5rem 0.875rem;
		border: 1px solid var(--sui-control-border);
		border-radius: 1.75rem;
		background: var(--sui-control-bg);
		cursor: pointer;
	}
	.chips button[aria-pressed='true'] {
		color: var(--sui-on-brand-action);
		background: var(--sui-brand-action);
		border-color: var(--sui-brand-action);
	}
	.chips button:disabled {
		opacity: 0.55;
		cursor: default;
	}
	.chips button:focus-visible {
		outline: 2px solid var(--sui-focus);
		outline-offset: 2px;
	}
</style>
