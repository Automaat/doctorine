<script lang="ts">
	import { onMount } from 'svelte';
	import { Button, FormError, Textarea, Section } from '@smykla-skalski/sui';
	import { api } from '$lib/apiClient';
	import { purposes } from '$lib/deviceSync';
	import PhotographySummary from '$lib/PhotographySummary.svelte';
	import Editor from './Editor.svelte';
	import Telegram from './Telegram.svelte';
	import OutdoorContext from './OutdoorContext.svelte';
	import WorkTotals from './WorkTotals.svelte';
	import MusicPanel from './MusicPanel.svelte';
	import MovieTotals from './MovieTotals.svelte';
	import DeviceSummary from './DeviceSummary.svelte';
	import {
		attempts,
		propose,
		localTime,
		minutes,
		kinds,
		scales,
		type Consent,
		type Entry
	} from './journal';
	let { account }: { account: number } = $props();
	let consents = $state<Consent[]>([]);
	let events = $state<Entry[]>([]);
	let day = $state('');
	let history = $state(false);
	let busy = $state(true);
	let error = $state('');
	let notice = $state('');
	let text = $state('');
	let draft = $state<Entry>();
	let offered = false;
	const compact = $derived(draft?.revision === 0 && draft.provenance === 'routine');
	const active = $derived(
		consents.some((c) => c.source === 'doctorine' && c.purpose === 'journal' && c.granted)
	);
	const sensitive = $derived(
		consents.some((c) => c.source === 'doctorine' && c.purpose === 'sensitive' && c.granted)
	);
	const photography = $derived(
		consents.find((c) => c.source === 'device' && c.purpose === 'photography' && c.revision > 0)
	);
	const music = $derived(
		consents.find((c) => c.source === 'device' && c.purpose === 'music' && c.revision > 0)
	);
	const movies = $derived(
		consents.find((c) => c.source === 'device' && c.purpose === 'movies' && c.revision > 0)
	);
	const labels: Record<string, string> = {
		'open_meteo/weather': 'Open-Meteo · Weather and sunshine',
		'open_meteo/air': 'Open-Meteo · Air and pollen',
		'doctorine/journal': 'Doctorine · Journal entries',
		'doctorine/sensitive': 'Doctorine · Sensitive ratings (libido)',
		'telegram/journal': 'Telegram · Safe journal buttons only',
		'garmin-personal/context': 'Garmin · Sleep and activity clocks',
		'garmin-personal/extended': 'Garmin · Stress, recovery and training',
		'home-assistant/presence': 'Home Assistant · Presence (home, away or unknown)',
		'home-assistant/temperature': 'Home Assistant · Indoor temperature',
		'home-assistant/humidity': 'Home Assistant · Relative humidity',
		'home-assistant/light': 'Home Assistant · Illuminance'
	};
	function label(c: Consent) {
		if (c.source === 'device' && Object.hasOwn(purposes, c.purpose))
			return 'Device · ' + purposes[c.purpose];
		return labels[c.source + '/' + c.purpose] ?? c.source + ' · ' + c.purpose;
	}
	onMount(() => {
		day = localTime(new Date()).slice(0, 10);
		void refresh();
	});
	async function refresh(loadConsents = true) {
		busy = true;
		error = '';
		events = [];
		try {
			if (loadConsents) consents = await api.get<Consent[]>('/api/consents');
			if (active && !offered) {
				offered = true;
				start({ provenance: 'routine' });
				return;
			}
			events = await api.get<Entry[]>('/api/journal', {
				query: { from: day, to: day, history: String(history) }
			});
		} catch {
			error = 'Journal unavailable. Reload to try again.';
		} finally {
			busy = false;
		}
	}

	async function change(c: Consent) {
		busy = true;
		notice = '';
		try {
			await api.post('/api/consents', {
				...c,
				account_id: account,
				granted: !c.granted,
				revision: c.revision + 1
			});
			if (c.source === 'doctorine' && c.purpose === 'journal') text = '';
			await refresh();
		} catch {
			await refresh();
			error = 'Consent change unconfirmed. Check the current setting before retrying.';
		}
	}
	function startOnSelectedDay() {
		const current = localTime(new Date());
		const observed_at =
			day === current.slice(0, 10)
				? current
				: localTime(new Date(day + 'T' + current.slice(11, 19)));
		start({ observed_at });
	}
	function start(proposal: Partial<Entry>) {
		draft = {
			source: 'doctorine',
			client_id: crypto.randomUUID(),
			revision: 0,
			kind: 'check_in',
			provenance: 'spontaneous',
			...proposal,
			observed_at: proposal.observed_at ?? localTime(new Date())
		};
		error = '';
		text = '';
		notice = '';
	}
	function preview() {
		const proposal = propose(text, day);
		if (!proposal) {
			error = 'Enter one supported event and one exact time, or use the manual form.';
			return;
		}
		start(proposal);
	}
	async function close(saved?: Entry) {
		const showResults = compact;
		draft = undefined;
		if (!saved) {
			if (showResults) await refresh(false);
			return;
		}
		day = saved.day ?? day;
		history = false;
		notice = 'Entry saved.';
		await refresh();
	}
	async function withdraw(e: Entry) {
		if (!window.confirm('Withdraw this entry? Previous versions remain in history and export.'))
			return;
		busy = true;
		notice = '';
		try {
			await api.post('/api/journal', {
				account_id: account,
				entry: {
					source: e.source,
					client_id: e.client_id,
					revision: e.revision + 1,
					withdrawn: true
				}
			});
			notice = 'Entry withdrawn.';
			await refresh();
		} catch {
			error = 'Withdrawal unconfirmed. Reload to check history.';
			busy = false;
		}
	}
</script>

{#if compact && draft}
	<Editor {account} {sensitive} initial={draft} {close} compact />
{/if}

<Section title="Consent settings">
	<div id="consent" class="space-y-3">
		<p class="text-sm text-secondary">
			Choose what to record. Revoking stops new entries and keeps history. Telegram needs separate
			pairing. Only safe buttons and 1–5 ratings are allowed there.
		</p>
		{#if consents.some((c) => c.source === 'open_meteo')}
			<p class="text-sm text-secondary">
				Open-Meteo receives the selected one-degree cell, UTC dates, requested metrics and server IP
				on refresh. No account or journal data is sent. Granting access alone sends nothing. Daily
				refresh requires a second opt-in and saves your area code. Revoking stops it.
			</p>
		{/if}
		{#each consents as c}
			<div class="flex items-center justify-between gap-3">
				<div class="text-sm">
					{label(c)} · {c.granted ? 'On' : 'Off'}
					{#if c.source === 'garmin-personal' && c.purpose === 'context'}
						<p class="text-secondary">
							Save local time offsets and workout categories when enabled on the worker. Revoking
							keeps saved history and leaves metric sync running.
						</p>
					{:else if c.source === 'garmin-personal' && c.purpose === 'extended'}
						<p class="text-secondary">
							Save stress, Body Battery changes, workout durations and training effects when enabled
							on the worker. Workout categories need separate clock consent. Revoking keeps past
							readings and regular sync.
						</p>
					{/if}
				</div>
				<Button
					disabled={busy || !!draft}
					aria-label={(c.granted ? 'Revoke ' : 'Grant ') + label(c)}
					onclick={() => change(c)}>{c.granted ? 'Revoke' : 'Grant'}</Button
				>
			</div>
		{/each}
		{#if consents.some((c) => c.source === 'telegram' && c.purpose === 'journal' && c.granted)}
			<Telegram {account} {refresh} disabled={busy || !!draft} />
		{/if}
	</div>
</Section>

{#if !compact}
	<div class="flex flex-wrap items-end gap-3">
		<Button href="/journal/timeline">Travel and daily context</Button>
		{#if !busy && !draft}
			<Button href="/journal/comparisons">Porównania</Button>
			<Button href="/journal/assistant">Asystent dziennika</Button>
		{/if}
		<label class="field-label"
			>Journal day
			<input
				class="native-field"
				type="date"
				min="0001-01-01"
				max="9999-12-31"
				required
				value={day}
				disabled={busy || !!draft}
				onkeydown={(e) => {
					if (e.key === 'Enter') e.currentTarget.blur();
				}}
				onblur={(e) => {
					if (e.currentTarget.validity.valid && e.currentTarget.value !== day) {
						day = e.currentTarget.value;
						notice = '';
						void refresh();
					} else {
						e.currentTarget.value = day;
					}
				}}
			/></label
		>
		{#if active && !draft}
			<Button disabled={busy} tone="signal" onclick={startOnSelectedDay}>Add entry</Button>
			<Button disabled={busy} onclick={() => start({ kind: 'sleepiness' })}>Zapisz senność</Button>
		{/if}
	</div>
	{#if error}<FormError message={error} />{/if}
	{#if notice}<p role="status">{notice}</p>{/if}
	{#if draft}
		<Editor {account} {sensitive} initial={draft} {close} />
	{:else if active}
		<div class="space-y-2">
			<label class="field-label"
				>Describe one event in Polish
				<Textarea
					bind:value={text}
					maxlength={240}
					rows={2}
					autocomplete="off"
					spellcheck={false}
					placeholder="Drzemka o 14:30 przez 20 minut"
				/></label
			>
			<p class="text-sm text-secondary">
				Try “Energia 4 o 08:15” or “Kawa o 10:00 80 mg”. Text stays on this device. Check the date
				and offset before confirming.
			</p>
			<Button disabled={busy || !text.trim()} onclick={preview}>Preview entry</Button>
			<Button
				disabled={!text}
				onclick={() => {
					text = '';
					error = '';
				}}>Clear text</Button
			>
		</div>
	{:else if !busy}
		<p>Grant Doctorine journal access to add entries.</p>
	{/if}

	{#if day && !draft && !busy && consents.some((c) => c.source === 'open_meteo' && c.revision > 0)}
		{#key day}<OutdoorContext {day} {account} {consents} />{/key}
	{/if}

	{#if day && !draft && !busy && consents.some((c) => c.source === 'device' && c.purpose === 'work' && c.revision > 0)}
		{#key day}<WorkTotals {day} />{/key}
	{/if}

	{#if day && !draft && !busy && photography}
		{#key `${account}:${day}:${photography.revision}`}
			<PhotographySummary {day} {account} granted={photography.granted} />
		{/key}
	{/if}

	{#if day && !draft && !busy && music}
		{#key `${account}:${day}:${music.revision}`}
			<MusicPanel {day} {account} {consents} />
		{/key}
	{/if}

	{#if day && !draft && !busy && movies}
		{#key `${account}:${day}:${movies.revision}`}
			<MovieTotals {day} {account} />
		{/key}
	{/if}

	<Section title={history ? 'Revision history' : 'Entries'}>
		<div class="space-y-3">
			<Button
				disabled={busy || !!draft}
				onclick={() => {
					history = !history;
					void refresh();
				}}>{history ? 'Show current entries' : 'Show all revisions'}</Button
			>
			{#if busy}<p role="status">Loading journal…</p>
			{:else if !events.length && !error}<p class="text-sm text-secondary">
					No entries for this day.
				</p>{/if}
			{#if !busy && !history && events.some((e) => !e.withdrawn && e.scores?.morning_rest)}
				{#key day}<DeviceSummary {day} />{/key}
			{/if}
			<ol class="space-y-3">
				{#each events as e}
					<li class="space-y-2 rounded-md border border-line bg-surface p-4 wrap-anywhere">
						<p class="text-sm text-secondary">
							{e.source} · Version {e.revision}{history ? ' · ' + e.client_id : ''}
						</p>
						{#if e.withdrawn}<p>Withdrawn</p>
						{:else}
							<h3 class="font-semibold">
								{e.kind === 'context' ? 'Daily context · ' + e.context : kinds[e.kind]} · {e.observed_at.replace(
									'T',
									' '
								)}{e.timezone ? ' ' + e.timezone : ''}
							</h3>
							{#if e.kind !== 'context'}
								<p>
									{e.provenance === 'routine'
										? 'Wpis rutynowy'
										: e.provenance === 'spontaneous'
											? 'Wpis spontaniczny'
											: 'Tryb wpisu nieznany'}
								</p>
							{/if}
							{#if e.activity_attempt}<p>{attempts[e.activity_attempt]}</p>{/if}
							{#if e.activity}<p>{e.activity}</p>{/if}
							{#if e.ended_at}<p>
									{e.kind === 'context' ? '' : minutes(e) + ' min · '}Ends {e.ended_at.replace(
										'T',
										' '
									)}
								</p>{/if}
							{#if e.amount}<p>{e.amount} {e.unit}</p>{/if}
							{#if e.intensity}<p>Intensity {e.intensity}/5</p>{/if}
							{#if e.recovery}<p>Recovery {e.recovery}/5</p>{/if}
							{#each Object.entries(e.scores ?? {}) as [key, value]}<p>
									{key === 'pleasure' && e.activity_attempt === 'attempted'
										? 'Przyjemność po rozpoczęciu'
										: scales[key]}
									{value}/5
								</p>{/each}
							{#if !history && ['doctorine', 'telegram', 'device'].includes(e.source)}
								<div class="flex flex-wrap gap-2">
									{#if e.kind === 'context'}
										<Button href={'/journal/timeline?from=' + e.day}>Review period</Button>
									{:else if e.source === 'doctorine' || e.source === 'device'}
										<Button
											disabled={!active || !!draft || (!sensitive && !!e.scores?.libido)}
											onclick={() => {
												draft = e;
												notice = '';
												error = '';
											}}>Correct</Button
										>
									{/if}
									<Button disabled={!!draft} onclick={() => withdraw(e)}>Withdraw</Button>
								</div>
							{/if}
						{/if}
					</li>
				{/each}
			</ol>
		</div>
	</Section>
{/if}
