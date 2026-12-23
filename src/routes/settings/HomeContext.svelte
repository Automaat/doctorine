<script lang="ts">
	import { Button, FormError, Plate } from '@smykla-skalski/sui';
	import { onMount } from 'svelte';
	import { api } from '$lib/apiClient';
	import { homeAssistant } from '$lib/homeAssistant';

	const path = homeAssistant + '/context';
	const labels = {
		presence: 'Presence',
		temperature: 'Temperature',
		humidity: 'Relative humidity',
		light: 'Illuminance'
	};
	const units = { temperature: '°C', humidity: '%', light: 'lx' };
	const states = {
		ok: 'Recent readings',
		missing: 'Missing or stale readings',
		denied: 'Access denied',
		failed: 'Refresh failed'
	};
	interface Summary {
		covered_seconds: number;
		gap_seconds: number;
		home_seconds: number;
		away_seconds: number;
		transitions: number;
		average: number | null;
	}
	interface Metric {
		purpose: keyof typeof labels;
		series_id: number;
		granted: boolean;
		revision: number;
		available: boolean;
		daily: boolean;
		state: keyof typeof states | '';
		checked_at: string | null;
		day: Summary;
		sleep: Summary;
	}
	interface History {
		account_id: number;
		day: string;
		sleep_start: string;
		sleep_end: string;
		fallback: boolean;
		types: Metric[];
	}
	let { today, timezone }: { today: string; timezone: string } = $props();
	let history = $state<History>();
	let busy = $state(false);
	let error = $state('');
	let day = $state('');
	onMount(() => {
		day = today;
		void refresh();
	});
	async function refresh(metric?: Metric, daily?: boolean) {
		if (busy || !day || day > today) return;
		busy = true;
		error = '';
		try {
			if (metric && history) {
				await api.post(path + (daily === undefined ? '/sync' : '/schedule'), {
					account_id: history.account_id,
					purpose: metric.purpose,
					revision: metric.revision,
					daily
				});
			}
			history = await api.get<History>(path, { query: { day } });
		} catch {
			history = undefined;
			error = 'Cannot confirm the change or load history. Check consent and reload the day.';
		} finally {
			busy = false;
		}
	}
	function minutes(seconds: number) {
		return seconds > 0 && seconds < 60 ? '<1' : String(Math.round(seconds / 60));
	}
</script>

{#snippet summary(purpose: Metric['purpose'], s: Summary)}
	<p>{minutes(s.covered_seconds)} min covered · {minutes(s.gap_seconds)} min gap</p>
	{#if purpose === 'presence'}
		{#if s.covered_seconds}
			<p>Home {minutes(s.home_seconds)} min · Away {minutes(s.away_seconds)} min</p>
		{:else}
			<p>Presence unknown</p>
		{/if}
		{#if s.covered_seconds || s.transitions}<p>Transitions {s.transitions}</p>{/if}
	{:else if s.average !== null}
		<p>Average {s.average.toFixed(1)} {units[purpose]}</p>
	{:else}
		<p>No average</p>
	{/if}
{/snippet}

<Plate title="Home Assistant · Optional context" aria-label="Home context">
	<div class="space-y-4 text-sm">
		<p>
			Choose each type in <a class="underline" href="/journal#consent">Consent settings</a>. Refresh
			reads eight days for that type. Daily refresh checks at noon ({timezone}).
		</p>
		<div class="flex flex-wrap items-end gap-3">
			<label class="field-label"
				>Local day<input
					type="date"
					class="native-field"
					min="0001-01-01"
					max={today}
					bind:value={day}
					disabled={busy}
				/></label
			>
			<Button disabled={busy || !day || day > today} onclick={() => refresh()}>Load day</Button>
		</div>
		{#if error}<FormError message={error} />{/if}
		{#if history}
			<p class="text-secondary">
				Only consecutive valid readings up to 15 minutes apart count. Gaps mean unknown. Transitions
				count observed changes between home and away.
			</p>
			{#each history.types as metric (metric.purpose + '/' + metric.series_id)}
				<div class="space-y-2 border-t border-line pt-3">
					<h3 class="font-semibold">
						{labels[metric.purpose]}{metric.series_id ? ` · Source ${metric.series_id}` : ''}
					</h3>
					<p aria-live="polite">
						{metric.state ? states[metric.state] : 'No refresh yet'}
						{#if metric.checked_at}
							· {new Date(metric.checked_at).toLocaleString(undefined, { timeZone: timezone })}{/if}
					</p>
					{#if !metric.available}
						<p>Saved history · Source disconnected or no longer selected</p>
					{:else if !metric.granted}
						<p>Consent off</p>
					{:else}
						<div class="flex flex-wrap gap-2">
							<Button disabled={busy} onclick={() => refresh(metric)}
								>Refresh {labels[metric.purpose].toLowerCase()}</Button
							>
							<Button disabled={busy} onclick={() => refresh(metric, !metric.daily)}
								>{metric.daily ? 'Stop' : 'Enable'} daily {labels[
									metric.purpose
								].toLowerCase()}</Button
							>
						</div>
					{/if}
					<div class="grid gap-3 sm:grid-cols-2">
						<div>
							<strong>{history.day}{history.day === today ? ' so far' : ''}</strong>
							{@render summary(metric.purpose, metric.day)}
						</div>
						<div>
							<strong
								>{history.fallback ? 'Fallback' : 'Recorded sleep'} · {history.sleep_start.slice(
									11,
									16
								)}–{history.sleep_end.slice(11, 16)}</strong
							>
							{@render summary(metric.purpose, metric.sleep)}
						</div>
					</div>
				</div>
			{/each}
		{/if}
	</div>
</Plate>
