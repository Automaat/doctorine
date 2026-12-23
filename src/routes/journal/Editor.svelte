<script lang="ts">
	import { Button, FormError, TextInput } from '@smykla-skalski/sui';
	import { untrack } from 'svelte';
	import { api, ApiError } from '$lib/apiClient';
	import { kinds, scales, units, minutes, type Entry } from './journal';

	let {
		initial,
		account,
		sensitive,
		close
	}: {
		initial: Entry;
		account: number;
		sensitive: boolean;
		close: (saved?: Entry) => void;
	} = $props();
	const seed = untrack(() => initial);
	let kind = $state(seed.kind);
	let local = $state(seed.observed_at.slice(0, 19));
	const originalOffset = seed.observed_at.endsWith('Z') ? '+00:00' : seed.observed_at.slice(-6);
	let offset = $state(originalOffset);
	let duration = $state<number | null | undefined>(minutes(seed));
	let scores = $state<Record<string, number | undefined>>({ ...seed.scores });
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
		const sameInterval = sameStart && (duration ?? undefined) === minutes(seed);
		if (sameInterval && seed.timezone) entry.timezone = seed.timezone;
		if (kind === 'check_in') {
			const chosen = Object.entries(scores).filter(
				(pair): pair is [string, number] => pair[1] !== undefined
			);
			if (!chosen.length) throw new Error('Choose at least one rating.');
			entry.scores = Object.fromEntries(chosen);
		} else {
			if (sameInterval && seed.ended_at) {
				entry.ended_at = seed.ended_at;
			} else if (duration !== undefined && duration !== null) {
				if (duration <= 0) throw new Error('Duration must be positive.');
				const start = Date.parse(observed_at.replace(/(?:Z|[+-]\d\d:\d\d)$/, 'Z'));
				const localEnd = new Date(start + Math.round(duration * 60000));
				entry.ended_at = localEnd.toISOString().replace(/(?:\.000)?Z$/, offset);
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
		{seed.revision ? 'Correct version ' + seed.revision : 'Review journal entry'}
	</h2>
	<div class="grid gap-3 sm:grid-cols-3">
		<label class="field-label"
			>Event
			<select
				class="native-field"
				bind:value={kind}
				onchange={(e) => {
					unit = units[e.currentTarget.value]?.[0];
					amount = undefined;
				}}
			>
				{#each Object.entries(kinds) as [key, label]}<option value={key}>{label}</option>{/each}
			</select></label
		>
		<label class="field-label"
			>Local start
			<input
				class="native-field"
				required
				type="datetime-local"
				step="1"
				bind:value={local}
			/></label
		>
		<label class="field-label"
			>UTC offset
			<TextInput required bind:value={offset} placeholder="+00:00" /></label
		>
	</div>
	{#if kind === 'check_in'}
		<fieldset class="grid gap-3 sm:grid-cols-3">
			<legend class="mb-2 text-sm">Optional ratings · 1 lowest, 5 highest</legend>
			{#each Object.entries(scales) as [key, label]}
				{#if key !== 'libido' || (sensitive && seed.source !== 'device')}
					<label class="field-label"
						>{label}
						<select class="native-field" bind:value={scores[key]}>
							<option value={undefined}>No rating</option>
							{#each [1, 2, 3, 4, 5] as n}<option value={n}>{n}</option>{/each}
						</select></label
					>
				{/if}
			{/each}
		</fieldset>
	{:else}
		<div class="grid gap-3 sm:grid-cols-2">
			{#if seed.source !== 'device'}
				<label class="field-label"
					>Activity or detail (optional)
					<TextInput maxlength={120} bind:value={activity} /></label
				>
			{/if}
			<label class="field-label"
				>Duration in minutes (optional)
				<input
					type="number"
					min="0.00000001"
					step="any"
					max="1440"
					class="native-field"
					bind:value={duration}
				/></label
			>
			<label class="field-label"
				>Intensity (1–5, optional)
				<input type="number" min="1" max="5" class="native-field" bind:value={intensity} /></label
			>
			<label class="field-label"
				>Recovery (1–5, optional)
				<input type="number" min="1" max="5" class="native-field" bind:value={recovery} /></label
			>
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
		<Button type="submit" disabled={saving} tone="signal">Confirm entry</Button>
		<Button type="button" disabled={saving} onclick={() => close()}>Discard</Button>
	</div>
</form>
