<script lang="ts">
	import {
		Button,
		Checkbox,
		ChoiceCards,
		Disclosure,
		ErrorState,
		Field,
		FormError,
		Link,
		Section,
		SegmentedControl
	} from '@smykla-skalski/sui';
	import { api } from '$lib/apiClient';
	import { habits, outcomes, type Outcome, type Preset } from '$lib/experiments';
	import { formatNumber } from '$lib/format';
	import { count, tr } from '$lib/i18n';
	import { serverText } from '$lib/serverText';

	let {
		saving,
		start,
		cancel
	}: {
		saving: boolean;
		/** Creates the plan. A rejection shows its message beside the button. */
		start: (plan: object) => Promise<void>;
		/** Leaves the form, when there is an experiment to go back to. */
		cancel?: () => void;
	} = $props();

	type Catalog = { available: Preset[]; excluded: string[] };
	let catalog = $state<Catalog>();
	let failed = $state(false);
	let attempt = $state(0);
	let habit = $state<string | null>(null);
	let outcome = $state<string | null>('energy');
	let threshold = $state<string | number | null>(1);
	let previous = $state(true);
	let advanced = $state(false);
	let failure = $state('');
	const presets = $derived(catalog?.available ?? []);
	const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone;

	$effect(() => {
		void attempt;
		const controller = new AbortController();
		catalog = undefined;
		habit = null;
		failed = false;
		api
			.get<Catalog>('/api/experiments/presets', { signal: controller.signal })
			.then((options) => {
				if (!controller.signal.aborted) catalog = options;
			})
			.catch(() => {
				if (!controller.signal.aborted) failed = true;
			});
		return () => controller.abort();
	});

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (!presets.some((preset) => preset.habit === habit)) return;
		failure = '';
		try {
			await start({
				habit,
				outcome: outcome as Outcome,
				threshold: Number(threshold),
				previous_day: previous,
				time_zone: timeZone
			});
		} catch (error) {
			failure = error instanceof Error ? error.message : String(error);
		}
	}
</script>

<form onsubmit={submit}>
	<Section title={tr('Co chcesz zmienić?', 'What do you want to change?')}>
		{#if failed}
			<ErrorState
				title={tr('Nie udało się wczytać nawyków', 'Habits could not load')}
				description={tr('Spróbuj ponownie za chwilę', 'Try again in a moment')}
				onretry={() => (attempt += 1)}
			/>
		{:else if !catalog}
			<p class="text-secondary" role="status">{tr('Wczytywanie nawyków…', 'Loading habits…')}</p>
		{:else}
			<ChoiceCards
				label={tr('Zaznacz jeden nawyk', 'Pick one habit')}
				name="habit"
				options={presets.map((preset) => ({
					value: preset.habit,
					label: habits()[preset.habit],
					description: serverText(preset.reason)
				}))}
				bind:value={habit}
				required
				requiredLabel=""
				validationMessage={tr('Wybierz jeden nawyk', 'Choose one habit')}
				disabled={saving}
			/>
			{#if catalog.excluded.length}
				<div class="mt-3">
					<Disclosure
						summary={tr('Dlaczego niektóre są ukryte', 'Why some are hidden')}
						hint={count(
							catalog.excluded.length,
							['nawyk', 'nawyki', 'nawyków'],
							['habit', 'habits']
						)}
					>
						<ul class="grid gap-1 text-sm">
							{#each catalog.excluded as reason (reason)}<li>{serverText(reason)}</li>{/each}
						</ul>
						<p class="mt-2 text-sm">
							<Link href="/settings"
								>{tr('Zmień profil w ustawieniach', 'Change your profile in settings')}</Link
							>
						</p>
					</Disclosure>
				</div>
			{/if}
		{/if}
	</Section>
	<Section
		title={tr('Co chcesz oceniać?', 'What do you want to rate?')}
		description={tr('Raz dziennie, od 1 do 10', 'Once a day, from 1 to 10')}
	>
		<SegmentedControl
			label={tr('Codzienna ocena', 'Daily rating')}
			hideLabel
			name="outcome"
			options={Object.entries(outcomes()).map(([value, label]) => ({ value, label }))}
			bind:value={outcome}
			disabled={saving}
		/>
	</Section>
	<Section
		title={tr('Zacznij', 'Start')}
		description={previous
			? tr(
					'Plan rusza dziś, pierwszy wpis jutro rano. Potem planu nie da się zmienić',
					'The plan starts today and your first check-in is tomorrow morning. It cannot be changed later'
				)
			: tr(
					'Plan rusza dziś, pierwszy wpis też dziś. Potem planu nie da się zmienić',
					'The plan and your first check-in start today. It cannot be changed later'
				)}
	>
		<p class="mb-3">
			{tr(
				'Nie zmieniaj w tym czasie dawek leków ani suplementów.',
				'Do not change medicine or supplement doses for this.'
			)}
		</p>
		<Disclosure
			summary={tr('Ustawienia dodatkowe', 'More settings')}
			hint={`${tr('próg', 'threshold')} ${formatNumber(Number(threshold))} ${tr('pkt', 'pts')} · ${previous ? tr('wpis następnego ranka', 'check-in the next morning') : tr('wpis tego samego dnia', 'check-in the same day')}`}
			bind:open={advanced}
		>
			<div class="advanced" oninvalidcapture={() => (advanced = true)}>
				<Field
					label={tr('Ile punktów różnicy ma znaczenie?', 'How many points would matter to you?')}
					hint={tr(
						'O tyle ma wzrosnąć średnia ocena, aby uznać zmianę za wartą zachodu',
						'The average rating must rise by this much for the change to count'
					)}
					type="number"
					inputmode="decimal"
					name="threshold"
					min="0.1"
					max="9"
					step="0.1"
					bind:value={threshold}
					required
					requiredLabel=""
				/>
				<Checkbox
					bind:checked={previous}
					label={tr('Oceniam dzień następnego ranka', 'I rate each day the next morning')}
					description={tr(
						'Wyłącz, jeśli wolisz oceniać ten sam dzień wieczorem',
						'Turn off to rate the same day in the evening'
					)}
				/>
				<p class="text-sm text-secondary">
					{tr('Dni liczymy w strefie czasowej', 'Days follow the time zone')}
					{timeZone.replaceAll('_', ' ')}
				</p>
			</div>
		</Disclosure>
		{#if failure}<div class="mt-3"><FormError message={failure} /></div>{/if}
		<div class="mt-4 flex flex-wrap gap-2">
			<Button type="submit" loading={saving} disabled={!presets.length} tone="signal"
				>{tr('Zacznij eksperyment', 'Start experiment')}</Button
			>
			{#if cancel}<Button disabled={saving} onclick={cancel}>{tr('Anuluj', 'Cancel')}</Button>{/if}
		</div>
	</Section>
</form>

<style>
	.advanced {
		display: grid;
		gap: var(--sui-space-4);
		max-inline-size: 30rem;
		padding-block: var(--sui-space-2);
	}
</style>
