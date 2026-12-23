<script lang="ts">
	import { Button, FormError, TextInput } from '@smykla-skalski/sui';
	import { untrack } from 'svelte';
	import { api, ApiError } from '$lib/apiClient';
	import { kinds, personalEvents, units, minutes, endAfterMinutes, type Entry } from './journal';
	import CheckIn from './CheckIn.svelte';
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
		compact?: boolean;
		close: (saved?: Entry) => void;
	} = $props();
	const seed = untrack(() => initial);
	let kind = $state(seed.kind);
	let local = $state(seed.observed_at.slice(0, 19));
	const originalOffset = seed.observed_at.endsWith('Z') ? '+00:00' : seed.observed_at.slice(-6);
	let offset = $state(originalOffset);
	let duration = $state<number | null | undefined>(minutes(seed));
	let scores = $state<Record<string, number | undefined>>({ ...seed.scores });
	let attempt = $state(seed.activity_attempt);
	const instant = $derived(kind === 'sleepiness');
	const interval = $derived(kind === 'rest' || kind === 'absorption');
	let intensity = $state(seed.intensity);
	let recovery = $state(seed.recovery);
	let activity = $state(seed.activity ?? '');
	let amount = $state(seed.amount);
	let unit = $state(seed.unit ?? units[seed.kind]?.[0]);
	let error = $state('');
	let saving = $state(false);

	function collect(): Entry {
		const wallTime = local.length === 16 ? local + ':00' : local;
		const sameStart = wallTime === seed.observed_at.slice(0, 19) && offset === originalOffset;
		const observed_at = sameStart ? seed.observed_at : wallTime + offset;
		if (!/^[+-](?:0\d|1[0-4]):[0-5]\d$/.test(offset) || !Number.isFinite(Date.parse(observed_at))) {
			throw new Error('Use a valid local time and UTC offset.');
		}
		const entry: Entry = {
			source: seed.source,
			client_id: seed.client_id,
			revision: seed.revision + 1,
			kind,
			observed_at
		};
		if (Object.hasOwn(personalEvents, kind)) entry.provenance = 'spontaneous';
		else if (seed.provenance && (kind === 'check_in' || seed.provenance === 'spontaneous'))
			entry.provenance = seed.provenance;
		const sameInterval = sameStart && (duration ?? undefined) === minutes(seed);
		if (sameInterval && seed.timezone) entry.timezone = seed.timezone;
		if (kind === 'check_in') {
			const chosen = Object.entries(scores).filter(
				(pair): pair is [string, number] => pair[1] !== undefined
			);
			if (!chosen.length && !attempt) throw new Error('Wybierz odpowiedź lub pomiń wpis.');
			if (attempt) entry.activity_attempt = attempt;
			if (chosen.length) entry.scores = Object.fromEntries(chosen);
			if (!attempt && scores.pleasure && scores.desire_to_act)
				throw new Error(
					'Zapisz chęć działania w osobnym wpisie, aby zachować wcześniejszą ocenę przyjemności.'
				);
		} else if (instant) {
			entry.intensity = intensity;
		} else {
			if (sameInterval && seed.ended_at) {
				entry.ended_at = seed.ended_at;
			} else if (duration !== undefined && duration !== null) {
				if (duration <= 0) throw new Error('Duration must be positive.');
				entry.ended_at = endAfterMinutes(observed_at, duration, offset);
			}
			if (activity.trim()) entry.activity = activity.trim();
			if (intensity) entry.intensity = intensity;
			if (recovery) entry.recovery = recovery;
			if (units[kind] && amount) {
				entry.amount = amount;
				entry.unit = unit;
			}
		}
		return entry;
	}

	async function confirm(event: SubmitEvent) {
		event.preventDefault();
		if (saving) return;
		error = '';
		let entry: Entry;
		try {
			entry = collect();
		} catch (e) {
			error = (e as Error).message;
			return;
		}
		saving = true;
		try {
			const saved = await api.post<Entry>('/api/journal', { account_id: account, entry });
			close(saved);
		} catch (e) {
			error =
				e instanceof ApiError
					? e.message
					: 'Save unavailable. Retry this preview or check history.';
		} finally {
			saving = false;
		}
	}
</script>

<form class="space-y-4 rounded-md border border-line bg-surface p-4" onsubmit={confirm}>
	<h2 class="font-semibold">
		{compact
			? 'Krótki wpis na dziś'
			: seed.revision
				? 'Correct version ' + seed.revision
				: 'Review journal entry'}
	</h2>
	<div class="grid gap-3 sm:grid-cols-3">
		{#if !compact}
			<label class="field-label"
				>Event
				<select
					class="native-field"
					value={kind}
					onchange={(e) => {
						const next = e.currentTarget.value;
						if (kind === 'sleepiness' || next === 'sleepiness') intensity = undefined;
						kind = next;
						unit = units[kind]?.[0];
						amount = undefined;
					}}
				>
					{#each Object.entries(kinds) as [key, label]}
						{#if seed.source === 'doctorine' || !Object.hasOwn(personalEvents, key)}<option
								value={key}>{label}</option
							>{/if}
					{/each}
				</select></label
			>
		{/if}
		<label class="field-label"
			>{compact ? 'Data i godzina' : 'Local start'}
			<input
				class="native-field"
				required
				type="datetime-local"
				step="1"
				bind:value={local}
			/></label
		>
		<label class="field-label"
			>{compact ? 'Przesunięcie względem UTC' : 'UTC offset'}
			<TextInput required bind:value={offset} placeholder="+00:00" /></label
		>
	</div>
	{#if kind === 'check_in'}
		<CheckIn {seed} {sensitive} {compact} bind:scores bind:attempt />
	{:else if instant}
		<Rating field="sleepiness" required bind:value={intensity} />
	{:else}
		{#if kind === 'absorption'}<p>
				Potwierdzam okres intensywnego pochłonięcia czynnością. Samo skupienie nie wystarcza.
			</p>{/if}
		<div class="grid gap-3 sm:grid-cols-2">
			{#if seed.source !== 'device'}
				<label class="field-label"
					>Activity or detail (optional)
					<TextInput maxlength={120} bind:value={activity} /></label
				>
			{/if}
			<label class="field-label"
				>Duration in minutes {interval ? '(required)' : '(optional)'}
				<input
					type="number"
					required={interval}
					min="0.00000001"
					step="any"
					max="1440"
					class="native-field"
					bind:value={duration}
				/></label
			>
			<Rating field="intensity" label="Nasilenie" bind:value={intensity} />
			<Rating field="recovery" label="Regeneracja po zdarzeniu" bind:value={recovery} />
			{#if units[kind]}
				<label class="field-label"
					>Amount (optional)
					<input
						type="number"
						min="0.001"
						max="100000"
						step="any"
						class="native-field"
						bind:value={amount}
					/></label
				>
				<label class="field-label"
					>Unit
					<select class="native-field" bind:value={unit}>
						{#each units[kind] as u}<option value={u}>{u}</option>{/each}
					</select></label
				>
			{/if}
		</div>
	{/if}
	{#if error}<FormError message={error} />{/if}
	<div class="flex flex-wrap gap-2">
		<Button type="submit" disabled={saving} tone="signal"
			>{compact ? 'Zapisz wpis' : 'Confirm entry'}</Button
		>
		<Button type="button" disabled={saving} onclick={() => close()}
			>{compact ? 'Pomiń wpis' : 'Discard'}</Button
		>
	</div>
</form>
