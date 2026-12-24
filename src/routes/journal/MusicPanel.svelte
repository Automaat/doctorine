<script lang="ts">
	import { Button, FormError, Section } from '@smykla-skalski/sui';
	import { api } from '$lib/apiClient';
	import { before, duration, week, type MusicRow, type MusicTotal } from './music';
	import type { Consent } from './journal';

	let { account, day, consents }: { account: number; day: string; consents: Consent[] } = $props();
	const path = '/api/sync/aggregates';
	const granted = $derived(
		consents.some((c) => c.source === 'device' && c.purpose === 'music' && c.granted)
	);
	let rows = $state<MusicRow[]>();
	let error = $state('');
	let editing = $state(false);
	let busy = $state(false);
	let generation = 0;
	let controller: AbortController;
	$effect(() => {
		void account;
		void day;
		controller = new AbortController();
		rows = undefined;
		editing = busy = false;
		error = '';
		return () => {
			controller.abort();
			generation++;
		};
	});
	let seconds = $state<number>();
	let plays = $state<number>();
	let skips = $state<number>();
	let coverage = $state<MusicTotal['coverage']>('partial');
	const selected = $derived(rows?.find((row) => row.day === day));
	const row = $derived(selected && 'values' in selected ? selected : undefined);
	const recent = $derived(week(rows ?? [], before(day, 6), day));
	const prior = $derived(week(rows ?? [], before(day, 13), before(day, 7)));
	const delta = $derived(
		recent.seconds !== undefined && prior.seconds !== undefined
			? recent.seconds - prior.seconds
			: undefined
	);

	async function load() {
		const request = ++generation;
		busy = true;
		editing = false;
		error = '';
		rows = undefined;
		try {
			const totals = await api.get<MusicRow[]>(path, {
				signal: controller.signal,
				query: { family: 'music', from: before(day, 13), to: day }
			});
			if (generation === request) rows = totals;
		} catch {
			if (generation !== request) return;
			error = 'Listening totals unavailable. Try again.';
		} finally {
			if (generation === request) busy = false;
		}
	}

	function edit() {
		if (!row) return;
		seconds = row.values.listening_seconds;
		plays = row.values.plays;
		skips = row.values.skips;
		coverage = row.coverage;
		editing = true;
	}

	async function change(withdraw: boolean) {
		if (!row || busy || (!withdraw && !granted)) return;
		if (withdraw && !window.confirm('Withdraw this day permanently? No client can replace it.'))
			return;
		const request = ++generation;
		const identity = { family: 'music', day, revision: row.revision + 1 };
		const aggregate = withdraw
			? { ...identity, withdrawn: true }
			: {
					...identity,
					offset_minutes: row.offset_minutes,
					coverage,
					values: {
						listening_seconds: seconds ?? undefined,
						plays: plays ?? undefined,
						skips: skips ?? undefined
					}
				};
		busy = true;
		error = '';
		try {
			const saved = await api.post<MusicRow>(path, { account_id: account, aggregate });
			if (generation !== request) return;
			rows = rows?.map((r) => (r.day === day ? saved : r));
			editing = false;
		} catch {
			if (generation !== request) return;
			rows = undefined;
			editing = false;
			error = 'Change unconfirmed. Refresh and check the day before trying again.';
		} finally {
			if (generation === request) busy = false;
		}
	}
</script>

<Section title="Apple Music">
	<div class="space-y-3">
		<p class="text-sm text-secondary">
			Only daily totals from a paired client. Partial days cover observed playback only. Missing
			time stays unknown. Journal comparisons use complete days with known listening time.
		</p>
		{#if !granted}<p>Music access is off. You can still review or withdraw saved totals.</p>{/if}
		<Button disabled={busy} onclick={load}
			>{rows || error ? 'Refresh listening totals' : 'Show listening totals'}</Button
		>
		{#if error}<FormError message={error} />{/if}
		{#if rows}
			<h3 class="font-semibold">{day}</h3>
			{#if row}
				<p>
					{duration(row.values.listening_seconds)} · {row.coverage} · Plays: {row.values.plays ??
						'Unknown'} · Skips: {row.values.skips ?? 'Unknown'}
				</p>
				{#if editing && granted}
					<form
						class="space-y-3"
						onsubmit={(e) => {
							e.preventDefault();
							void change(false);
						}}
					>
						<p class="text-sm">
							Leave unknown values blank. After a correction only you can edit this day in
							Doctorine.
						</p>
						<div class="grid gap-3 md:grid-cols-4">
							<label class="field-label"
								>Listening seconds<input
									class="native-field"
									type="number"
									min="0"
									max="90000"
									bind:value={seconds}
								/></label
							>
							<label class="field-label"
								>Plays<input
									class="native-field"
									type="number"
									min="0"
									max="10000"
									bind:value={plays}
								/></label
							>
							<label class="field-label"
								>Skips<input
									class="native-field"
									type="number"
									min="0"
									max="10000"
									bind:value={skips}
								/></label
							>
							<label class="field-label"
								>Coverage<select class="native-field" bind:value={coverage}
									><option value="partial">Partial</option><option value="complete">Complete</option
									></select
								></label
							>
						</div>
						<Button
							type="submit"
							disabled={busy || (seconds == null && plays == null && skips == null)}
							>Save correction</Button
						>
						<Button type="button" disabled={busy} onclick={() => (editing = false)}>Cancel</Button>
					</form>
				{:else}
					{#if granted}<Button disabled={busy} onclick={edit}>Correct listening totals</Button>{/if}
					<Button disabled={busy} onclick={() => change(true)}>Withdraw listening totals</Button>
				{/if}
			{:else}
				<p>{selected ? 'Listening totals withdrawn.' : 'No listening totals for this day.'}</p>
			{/if}
			<div class="grid gap-3 md:grid-cols-2">
				{#each [recent, prior] as period}
					<div class="rounded-md border border-line bg-surface p-3">
						<p class="text-sm text-secondary">{period.from} – {period.to}</p>
						<p>
							{duration(period.seconds)} · Listening days: {period.active} / {period.measured} timed ·
							Partial days: {period.partial}
						</p>
					</div>
				{/each}
			</div>
			<p class="text-sm">
				Change in recorded time: {delta === undefined
					? 'Unknown'
					: (delta > 0 ? '+' : delta < 0 ? '−' : '') + duration(Math.abs(delta))}. Coverage can
				differ between weeks.
			</p>
		{/if}
	</div>
</Section>
