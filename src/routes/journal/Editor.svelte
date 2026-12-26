<script lang="ts">
	import { untrack } from 'svelte';
	import {
		Button,
		Disclosure,
		Field,
		FormError,
		Section,
		Select,
		TextInput
	} from '@smykla-skalski/sui';
	import { api, ApiError } from '$lib/apiClient';
	import { formatDate, relativeDay } from '$lib/format';
	import { tr } from '$lib/i18n';
	import FormModal from '$lib/ui/FormModal.svelte';
	import ObservationAnswer from './ObservationAnswer.svelte';
	import CheckIn from './CheckIn.svelte';
	import {
		endAfterMinutes,
		kinds,
		localOffset,
		localTime,
		minutes,
		offsetOf,
		personalKinds,
		unitLabel,
		units,
		validOffset,
		type CheckContext,
		type Morning,
		type Entry
	} from './journal';
	import Rating from './Rating.svelte';

	let {
		initial,
		account,
		sensitive,
		compact = false,
		close
	}: {
		initial: Entry;
		account: number;
		sensitive: boolean;
		/** Draws the short check-in in the page. Otherwise the whole form opens in a dialog. */
		compact?: boolean;
		/** Runs once, with the saved entry or with nothing after a skip or a cancel. */
		close: (saved?: Entry) => void;
	} = $props();
	const seed = untrack(() => initial);
	const seedClock = seed.observed_at.slice(0, 16);
	const seedOffset = offsetOf(seed.observed_at);
	const loadBearing = ['energy', 'symptom', 'sensory_load', 'social_load'];

	let open = $state(true);
	let saved: Entry | undefined;
	let kind = $state(seed.kind);
	let local = $state(seedClock);
	let offset = $state(seedOffset);
	let duration = $state<number | null | undefined>(minutes(seed));
	let scores = $state<Record<string, number | undefined>>(
		seed.kind === 'check_in' ? { ...seed.scores } : {}
	);
	let morning = $state<Morning>({ ...seed.morning });
	let attempt = $state(seed.activity_attempt);
	let context = $state<CheckContext>(
		seed.kind === 'check_in'
			? {
					yawned: seed.yawned,
					bored: seed.bored,
					uneasy: seed.uneasy,
					after_start_difficulty: seed.after_start_difficulty
				}
			: {}
	);
	let bored = $state(seed.kind === 'yawning' ? seed.bored : undefined);
	let singleTopic = $state(seed.single_topic);
	const instant = $derived(kind === 'sleepiness' || kind === 'yawning');
	let yawningScore = $state(seed.kind === 'yawning' ? seed.scores?.sleepiness : undefined);
	const interval = $derived(kind === 'rest' || kind === 'absorption');
	let intensity = $state(seed.intensity);
	let recovery = $state(seed.recovery);
	let activity = $state(seed.activity ?? '');
	let amount = $state(seed.amount);
	let unit = $state(seed.unit ?? units[seed.kind]?.[0]);
	let error = $state('');
	let saving = $state(false);
	let zoneOpen = $state(false);
	let rating = $state(!!(seed.intensity || seed.recovery));
	const choices = $derived(
		Object.entries(kinds())
			.filter(([key]) => seed.source === 'doctorine' || !personalKinds.includes(key))
			.map(([value, label]) => ({ value, label }))
	);

	$effect(() => {
		if (!open) untrack(() => close(saved));
	});

	/** Follows the reader's own clock when the date moves, unless the offset came from elsewhere. */
	let own =
		!(seed.revision && seed.kind === 'caffeine') && localOffset(seedClock) === seedOffset
			? seedOffset
			: undefined;
	let usedLocalOffset = false;
	const correctionOffset = $derived(
		seed.revision && kind === 'caffeine' && local !== seedClock ? localOffset(local) : undefined
	);
	function useLocalOffset() {
		if (!correctionOffset) return;
		offset = correctionOffset;
		usedLocalOffset = true;
	}

	function followClock() {
		if (usedLocalOffset && local === seedClock) {
			offset = seedOffset;
			usedLocalOffset = false;
		}
		if (correctionOffset && correctionOffset !== offset) zoneOpen = true;
		if (offset === own) offset = own = localOffset(local) ?? offset;
	}

	function changeKind(next: string) {
		if (kind === 'sleepiness' || next === 'sleepiness') intensity = undefined;
		if (kind === 'yawning') {
			yawningScore = undefined;
			bored = undefined;
		}
		if (kind === 'absorption') singleTopic = undefined;
		kind = next;
		unit = units[kind]?.[0];
		amount = undefined;
	}

	function collect(): Entry {
		const sameStart = local === seedClock && offset === seedOffset;
		const localStamp =
			local === seedClock ? seed.observed_at.replace(/(?:Z|[+-]\d\d:\d\d)$/, '') : local + ':00';
		const observed_at = sameStart ? seed.observed_at : localStamp + offset;
		if (!validOffset(offset) || !Number.isFinite(Date.parse(observed_at))) {
			zoneOpen = true;
			throw new Error(
				tr(
					'Sprawdź datę, godzinę i przesunięcie względem UTC',
					'Check the date, the time and the UTC offset'
				)
			);
		}
		const entry: Entry = {
			source: seed.source,
			client_id: seed.client_id,
			revision: seed.revision + 1,
			kind,
			observed_at
		};
		if (personalKinds.includes(kind)) entry.provenance = 'spontaneous';
		else if (seed.provenance && (kind === 'check_in' || seed.provenance === 'spontaneous'))
			entry.provenance = seed.provenance;
		const sameInterval = sameStart && (duration ?? undefined) === minutes(seed);
		if (sameInterval && seed.timezone) entry.timezone = seed.timezone;
		if (kind === 'check_in') {
			const chosen = Object.entries(scores).filter(
				(pair): pair is [string, number] => pair[1] !== undefined
			);
			if (Object.values(morning).some((v) => v !== undefined)) entry.morning = { ...morning };
			const answers = Object.entries(context).filter(([, value]) => value !== undefined);
			Object.assign(entry, Object.fromEntries(answers));
			if (!chosen.length && !attempt && !entry.morning && !answers.length)
				throw new Error(
					compact
						? tr('Wybierz choć jedną ocenę albo pomiń', 'Choose at least one rating or skip')
						: tr('Wybierz choć jedną odpowiedź', 'Choose at least one answer')
				);
			if (attempt) entry.activity_attempt = attempt;
			if (chosen.length) entry.scores = Object.fromEntries(chosen);
			if (!attempt && scores.pleasure && scores.desire_to_act)
				throw new Error(
					tr(
						'Zapisz chęć działania w osobnym wpisie. Ten ma starszą ocenę przyjemności',
						'Save your drive to act in a separate entry. This one holds an older enjoyment rating'
					)
				);
		} else if (kind === 'yawning') {
			if (bored !== undefined) entry.bored = bored;
			if (yawningScore !== undefined) entry.scores = { sleepiness: yawningScore };
		} else if (instant) {
			entry.intensity = intensity;
		} else {
			if (sameInterval && seed.ended_at) {
				entry.ended_at = seed.ended_at;
			} else if (duration !== undefined && duration !== null) {
				if (duration <= 0)
					throw new Error(
						tr('Czas trwania musi być większy od zera', 'The duration must be more than zero')
					);
				entry.ended_at = endAfterMinutes(observed_at, duration, offset);
			}
			if (activity.trim()) entry.activity = activity.trim();
			if (intensity) entry.intensity = intensity;
			if (recovery) entry.recovery = recovery;
			if (kind === 'absorption' && singleTopic !== undefined) entry.single_topic = singleTopic;
			if (units[kind] && amount !== undefined && amount !== null) {
				entry.amount = amount;
				entry.unit = unit;
			}
		}
		return entry;
	}

	/** Saves the form. The same entry can be sent again, because the server stores it once. */
	async function submit(): Promise<Entry> {
		const entry = collect();
		try {
			return await api.post<Entry>('/api/journal', { account_id: account, entry });
		} catch (reason) {
			if (reason instanceof ApiError) throw reason;
			throw new Error(
				tr(
					'Nie wiadomo, czy wpis się zapisał. Spróbuj ponownie, na pewno się nie powtórzy',
					'The save is not confirmed. Try again, the entry will not repeat'
				),
				{ cause: reason }
			);
		}
	}

	async function confirm(event: SubmitEvent) {
		event.preventDefault();
		if (saving) return;
		error = '';
		saving = true;
		try {
			close(await submit());
		} catch (reason) {
			error = (reason as Error).message;
		} finally {
			saving = false;
		}
	}
</script>

{#snippet clock()}
	<label class="field-label"
		><span>{tr('Data i godzina', 'Date and time')}</span>
		<input
			class="native-field"
			type="datetime-local"
			required={!compact}
			bind:value={local}
			onchange={followClock}
		/>
	</label>
{/snippet}

{#snippet zone()}
	<Field
		label={tr('Przesunięcie względem UTC', 'UTC offset')}
		hint={tr(
			'Sprawdź przesunięcie dla daty i miejsca zdarzenia',
			'Check the offset for the date and place of the event'
		)}
		bind:value={offset}
		oninput={() => (usedLocalOffset = false)}
		placeholder="+01:00"
		autocomplete="off"
	/>
{/snippet}

{#if compact}
	<Section
		title={tr('Jak się teraz czujesz?', 'How do you feel right now?')}
		description={tr(
			'Wystarczy jedna odpowiedź. Resztę możesz pominąć',
			'One answer is enough. Skip the rest if you like'
		)}
	>
		<form class="check" onsubmit={confirm}>
			<CheckIn {seed} {sensitive} bind:scores bind:attempt bind:morning bind:context>
				<Disclosure
					summary={tr('Data i godzina', 'Date and time')}
					hint={`${relativeDay(local, localTime(new Date()))}, ${local.slice(11)}`}
					bind:open={zoneOpen}
				>
					<div class="when">{@render clock()}{@render zone()}</div>
				</Disclosure>
			</CheckIn>
			{#if error}<FormError message={error} />{/if}
			<div class="answers">
				<Button type="submit" loading={saving} tone="signal">{tr('Zapisz', 'Save')}</Button>
				<Button type="button" disabled={saving} onclick={() => close()}
					>{tr('Pomiń', 'Skip')}</Button
				>
			</div>
		</form>
	</Section>
{:else}
	<FormModal
		bind:open
		title={seed.revision ? tr('Popraw wpis', 'Correct entry') : tr('Nowy wpis', 'New entry')}
		description={seed.revision ? formatDate(seed.observed_at) : undefined}
		submitLabel={tr('Zapisz wpis', 'Save entry')}
		save={async () => {
			saved = await submit();
		}}
	>
		<label class="field-label"
			><span>{tr('Rodzaj wpisu', 'Entry type')}</span>
			<Select
				value={kind}
				options={choices}
				onchange={(event) => changeKind(event.currentTarget.value)}
			/>
		</label>
		{#if kind === 'check_in'}
			<CheckIn {seed} {sensitive} bind:scores bind:attempt bind:morning bind:context />
		{:else if kind === 'yawning'}
			<p class="text-sm text-secondary">
				{tr(
					'Możesz zapisać samo ziewanie. Ocena senności jest opcjonalna.',
					'You can save yawning on its own. Rating sleepiness is optional.'
				)}
			</p>
			<Rating field="sleepiness" bind:value={yawningScore} />
			<ObservationAnswer field="bored" bind:value={bored} />
		{:else if instant}
			<Rating field="sleepiness" required bind:value={intensity} />
		{:else}
			{#if kind === 'absorption'}
				<p class="text-sm text-secondary">
					{tr(
						'Zapisując, potwierdzasz, że ta czynność pochłonęła Cię bez reszty. Samo skupienie nie wystarcza.',
						'By saving, you confirm that this activity absorbed you completely. Focus alone is not enough.'
					)}
				</p>
				<ObservationAnswer field="single_topic" bind:value={singleTopic} />
			{/if}
			{#if units[kind]}
				<div class="pair">
					<label class="field-label"
						><span
							>{kind === 'caffeine'
								? unit === 'mg'
									? tr('Dawka kofeiny (opcjonalnie)', 'Caffeine dose (optional)')
									: tr('Objętość napoju (opcjonalnie)', 'Drink volume (optional)')
								: tr('Ilość (opcjonalnie)', 'Amount (optional)')}</span
						>
						<input
							type="number"
							inputmode="decimal"
							min={kind === 'caffeine' && unit === 'mg' && seed.source === 'doctorine' ? 0 : 0.001}
							max="100000"
							step="any"
							class="native-field"
							bind:value={amount}
						/>
					</label>
					<label class="field-label"
						><span>{tr('Jednostka', 'Unit')}</span>
						<Select
							value={unit}
							onchange={(event) => {
								if (kind === 'caffeine') amount = undefined;
								unit = event.currentTarget.value;
							}}
							options={units[kind].map((value) => ({ value, label: unitLabel(value) }))}
						/>
					</label>
				</div>
				{#if kind === 'caffeine'}
					<p class="text-sm text-secondary">
						{tr(
							'Jeśli nie znasz dawki, zostaw pole puste. Objętość w ml nie określa dawki w mg.',
							'Leave the dose blank if unknown. Drink volume in ml does not tell us the dose in mg.'
						)}
					</p>
				{/if}
			{/if}
			{#if seed.source !== 'device'}
				<label class="field-label"
					><span>{tr('Co dokładnie? (opcjonalnie)', 'What exactly? (optional)')}</span>
					<TextInput maxlength={120} autocomplete="off" bind:value={activity} />
				</label>
			{/if}
			{#if loadBearing.includes(kind)}{@render strength()}{/if}
			<label class="field-label"
				><span
					>{interval
						? tr('Czas trwania w minutach', 'Duration in minutes')
						: tr('Czas trwania w minutach (opcjonalnie)', 'Duration in minutes (optional)')}</span
				>
				<input
					type="number"
					inputmode="decimal"
					required={interval}
					min="0.00000001"
					step="any"
					max="1440"
					class="native-field"
					bind:value={duration}
				/>
			</label>
		{/if}
		{@render clock()}
		{#if correctionOffset && correctionOffset !== offset}
			<div class="grid justify-items-start gap-2">
				<p role="status">
					{tr(
						`Wybrano UTC${offset}. Czy użyć lokalnego przesunięcia dla tej godziny?`,
						`UTC${offset} is selected. Use the local offset for this time?`
					)}
				</p>
				<Button type="button" onclick={useLocalOffset}>
					{tr(`Użyj UTC${correctionOffset}`, `Use UTC${correctionOffset}`)}
				</Button>
			</div>
		{/if}
		<div>
			{#if kind !== 'check_in' && !instant}
				<Disclosure
					summary={loadBearing.includes(kind)
						? tr('Oceń regenerację', 'Rate your recovery')
						: tr('Oceń nasilenie i regenerację', 'Rate intensity and recovery')}
					bind:open={rating}
				>
					<div class="grid gap-5">
						{#if !loadBearing.includes(kind)}{@render strength()}{/if}
						<Rating
							field="recovery"
							label={tr('Regeneracja po zdarzeniu', 'Recovery afterwards')}
							bind:value={recovery}
						/>
					</div>
				</Disclosure>
			{/if}
			<Disclosure
				summary={tr('Strefa czasowa', 'Time zone')}
				hint={`UTC${offset}`}
				bind:open={zoneOpen}
			>
				{@render zone()}
			</Disclosure>
		</div>
	</FormModal>
{/if}

{#snippet strength()}
	<Rating field="intensity" label={tr('Nasilenie', 'Intensity')} bind:value={intensity} />
{/snippet}

<style>
	.check {
		display: grid;
		gap: var(--sui-space-4);
	}
	.answers {
		display: flex;
		flex-wrap: wrap;
		gap: var(--sui-space-2);
		margin-block-start: var(--sui-space-2);
	}
	.when {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 14rem), 1fr));
		gap: var(--sui-space-4);
		max-inline-size: 34rem;
	}
	.pair {
		display: grid;
		grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
		gap: var(--sui-space-3);
	}
</style>
