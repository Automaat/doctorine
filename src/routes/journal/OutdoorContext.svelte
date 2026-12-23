<script lang="ts">
	import { onMount } from 'svelte';
	import { Button, FormError, Section } from '@smykla-skalski/sui';
	import { api, ApiError } from '$lib/apiClient';
	import type { Consent } from './journal';

	type Area = { id: string; token: string; first: string; last: string; supported: boolean };
	type Reading = {
		name: string;
		value: number | null;
		unit: string;
		samples: number;
		quality: string;
		reason?: string;
	};
	type State = {
		purpose: string;
		area: string;
		area_code: string;
		retired: boolean;
		no_coverage: boolean;
		settings_revision: number;
		day_revision: number;
		withdrawn: boolean;
		attempted_at: string | null;
		fetched_at: string | null;
		summary: { day: string; hours: number; readings: Reading[] } | null;
	};
	type Snapshot = { areas: Area[]; states: State[] };
	let { account, day, consents }: { account: number; day: string; consents: Consent[] } = $props();
	const names: Record<string, string> = {
		temperature_2m: 'Temperature',
		surface_pressure: 'Surface pressure',
		cloud_cover: 'Cloud cover',
		sunshine_duration: 'Sunshine',
		pm2_5: 'PM2.5',
		pm10: 'PM10',
		alder_pollen: 'Alder pollen',
		birch_pollen: 'Birch pollen',
		grass_pollen: 'Grass pollen',
		mugwort_pollen: 'Mugwort pollen',
		olive_pollen: 'Olive pollen',
		ragweed_pollen: 'Ragweed pollen'
	};
	const path = '/api/journal/outdoors';
	let snapshot = $state<Snapshot>();
	let selection = $state<Record<string, string>>({ weather: '', air: '' });
	const panels = $derived(
		snapshot?.states.map((s) => ({
			s,
			grant: consents.find((c) => c.source === 'open_meteo' && c.purpose === s.purpose),
			area: snapshot?.areas.find((a) => a.token === selection[s.purpose]),
			title: s.purpose === 'weather' ? 'Weather and sunshine' : 'Air and pollen'
		})) ?? []
	);
	let busy = $state(false);
	let error = $state('');
	let notice = $state('');
	onMount(() => {
		void load();
	});

	async function load() {
		try {
			snapshot = await api.get<Snapshot>(path, { query: { day, account_id: account } });
		} catch {
			error = 'Outdoor context unavailable. Reload to try again.';
			snapshot = undefined;
		}
	}
	async function update(s: State, action: string, grant?: Consent) {
		if (
			action === 'withdraw' &&
			!window.confirm('Remove this daily summary and stop daily refresh for this source?')
		)
			return;
		busy = true;
		notice = error = '';
		try {
			snapshot = await api.post<Snapshot>(path, {
				account_id: account,
				day,
				purpose: s.purpose,
				action,
				selection: selection[s.purpose],
				grant_revision: grant?.revision,
				settings_revision: s.settings_revision,
				day_revision: s.day_revision
			});
			notice =
				action === 'refresh'
					? snapshot.states.find((row) => row.purpose === s.purpose)?.no_coverage
						? 'No new readings available.'
						: 'Daily summary updated.'
					: action === 'withdraw'
						? 'Summary removed. Daily refresh is off.'
						: action === 'start'
							? 'Daily refresh enabled.'
							: 'Daily refresh stopped.';
			selection[s.purpose] = '';
		} catch (e) {
			error =
				e instanceof ApiError && [400, 422, 429, 502].includes(e.status)
					? e.message
					: 'Change unconfirmed. Check settings and reload before retrying.';
			await load();
		} finally {
			busy = false;
		}
	}
</script>

<Section title="Outdoor context">
	<div class="space-y-3">
		<p class="text-sm text-secondary">
			Open-Meteo · CAMS ENSEMBLE air data. Model estimates for {day}. Values are hourly means except
			total sunshine. Pollen depends on seasonal coverage.
		</p>
		{#if error}<FormError message={error} />{/if}
		{#if notice}<p role="status">{notice}</p>{/if}
		{#if snapshot}
			{#if !snapshot.areas.length}
				<p>No outdoor areas configured. Refresh is off.</p>
			{:else}
				<p class="text-sm text-secondary">
					Choose a code provided by your operator. Refresh sends the coarse cell and dates to
					Open-Meteo. Daily refresh saves the code and checks yesterday on startup and hourly.
					Manual refresh replaces the selected day's summary.
				</p>
			{/if}
			<div class="grid gap-3 md:grid-cols-2">
				{#each panels as { s, grant, area, title } (s.purpose)}
					<div class="space-y-3 rounded-md border border-line bg-surface p-4">
						<h3 class="font-semibold">{title}</h3>
						<p class="text-sm">Daily refresh · {s.area || 'Off'}</p>
						{#if s.area}<Button disabled={busy} onclick={() => update(s, 'stop')}
								>Disconnect daily refresh</Button
							>{/if}
						{#if !grant?.granted}
							<p class="text-sm text-secondary">Grant access in Consent settings to refresh.</p>
						{:else if snapshot.areas.length}
							<label class="field-label"
								>{title} area
								<select class="native-field" disabled={busy} bind:value={selection[s.purpose]}>
									<option value="">Choose area</option>
									{#each snapshot.areas as a}<option value={a.token}>{a.id}</option>{/each}
								</select>
							</label>
							{#if area}
								{#if !area.supported}<p>This calendar date does not exist in the selected area.</p>
								{:else if day < area.first || day > area.last}<p>
										Choose a completed day from {area.first} to {area.last} to refresh.
									</p>{/if}
								<div class="flex flex-wrap gap-2">
									<Button
										disabled={busy || !area.supported || day < area.first || day > area.last}
										onclick={() => update(s, 'refresh', grant)}>Refresh this day</Button
									>
									{#if area.id !== s.area}<Button
											disabled={busy || !area.supported}
											onclick={() => update(s, 'start', grant)}
											>Enable daily refresh for {area.id}</Button
										>{/if}
								</div>
							{/if}
						{/if}
						{#if s.no_coverage}
							<p>
								Last refresh returned no readings. {s.summary
									? 'Showing the previous summary.'
									: 'Retry after six hours.'}
							</p>
						{:else if s.attempted_at && s.attempted_at !== s.fetched_at && !s.withdrawn}<p>
								Last refresh failed. Retry after six hours.
							</p>{/if}
						{#if s.summary}
							<p class="text-sm text-secondary">
								{s.summary.day} · Recorded area {s.area_code}{s.retired
									? ' (previous definition)'
									: ''} · Retrieved {s.fetched_at}
							</p>
							<dl class="space-y-2">
								{#each s.summary.readings as m}
									<div class="flex flex-wrap justify-between gap-1 text-sm">
										<dt>{names[m.name]}</dt>
										<dd>
											{#if m.reason === 'unaligned_interval'}
												Unavailable · hourly intervals cross local midnight
											{:else}
												{m.value === null ? 'Unavailable' : m.value + ' ' + m.unit}
												{#if m.quality !== 'unavailable'}
													· {m.quality}{/if}
												({m.samples}/{s.summary.hours})
											{/if}
										</dd>
									</div>
								{/each}
							</dl>
							<Button disabled={busy} onclick={() => update(s, 'withdraw')}>Withdraw summary</Button
							>
						{:else}<p class="text-sm text-secondary">
								{s.withdrawn
									? 'Summary withdrawn.'
									: s.no_coverage
										? 'Unavailable for this day.'
										: 'No summary for this day.'}
							</p>{/if}
					</div>
				{/each}
			</div>
		{/if}
	</div>
</Section>
