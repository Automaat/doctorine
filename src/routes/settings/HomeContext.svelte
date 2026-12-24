<script lang="ts">
	import {
		Button,
		Disclosure,
		FormError,
		Link,
		Section,
		Skeleton,
		Switch
	} from '@smykla-skalski/sui';
	import { onMount } from 'svelte';
	import { api } from '$lib/apiClient';
	import { formatDate, formatDateTime, formatMinutes, formatNumber } from '$lib/format';
	import { homeAssistant } from '$lib/homeAssistant';
	import { count, tr } from '$lib/i18n';

	const path = homeAssistant + '/context';
	type Purpose = 'presence' | 'temperature' | 'humidity' | 'light';
	const labels = $derived<Record<Purpose, string>>({
		presence: tr('Obecność w domu', 'Presence at home'),
		temperature: tr('Temperatura', 'Temperature'),
		humidity: tr('Wilgotność', 'Humidity'),
		light: tr('Światło', 'Light')
	});
	const units = { temperature: '°C', humidity: '%', light: 'lx' };
	const states = $derived({
		ok: tr('Odczyty są aktualne', 'Readings are up to date'),
		missing: tr('Brakuje odczytów', 'Readings are missing'),
		denied: tr('Odmowa dostępu', 'Access denied'),
		failed: tr('Odświeżanie się nie udało', 'Refresh failed')
	});
	interface Summary {
		covered_seconds: number;
		gap_seconds: number;
		home_seconds: number;
		away_seconds: number;
		transitions: number;
		average: number | null;
	}
	interface Metric {
		purpose: Purpose;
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

	const several = (purpose: Purpose) =>
		(history?.types.filter((metric) => metric.purpose === purpose).length ?? 0) > 1;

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
			error = tr(
				'Nie udało się potwierdzić zmiany ani wczytać dnia. Sprawdź zgodę i wczytaj dzień ponownie.',
				'Cannot confirm the change or load history. Check consent and reload the day.'
			);
		} finally {
			busy = false;
		}
	}

	const time = (seconds: number) =>
		seconds > 0 && seconds < 60 ? '<1 min' : formatMinutes(seconds / 60);
</script>

{#snippet summary(purpose: Purpose, s: Summary)}
	{#if purpose === 'presence'}
		{#if s.covered_seconds}
			<dd>
				{tr('W domu', 'Home')}
				{time(s.home_seconds)}, {tr('poza domem', 'away')}
				{time(s.away_seconds)}
			</dd>
		{:else}
			<dd>{tr('Nie wiadomo', 'Presence unknown')}</dd>
		{/if}
		{#if s.covered_seconds || s.transitions}
			<dd class="text-sm text-secondary">
				{count(
					s.transitions,
					['wyjście lub powrót', 'wyjścia i powroty', 'wyjść i powrotów'],
					['departure or return', 'departures and returns']
				)}
			</dd>
		{/if}
	{:else if s.average !== null}
		<dd>
			{tr('Średnio', 'Average')}
			{formatNumber(s.average, { minimumFractionDigits: 1, maximumFractionDigits: 1 })}
			{units[purpose]}
		</dd>
	{:else}
		<dd>{tr('Brak średniej', 'No average')}</dd>
	{/if}
	<dd class="text-sm text-secondary">
		{time(s.covered_seconds)}
		{tr('pomiarów', 'covered')}, {time(s.gap_seconds)}
		{tr('przerw', 'of gaps')}
	</dd>
{/snippet}

<Section
	title={tr('Warunki w domu', 'Conditions at home')}
	description={tr(
		'Obecność, temperatura, wilgotność i światło',
		'Presence, temperature, humidity and light'
	)}
>
	<div class="max-w-3xl">
		<div class="flex flex-wrap items-end gap-3">
			<label class="field-label"
				><span>{tr('Dzień', 'Local day')}</span><input
					type="date"
					class="native-field"
					min="0001-01-01"
					max={today}
					bind:value={day}
					disabled={busy}
				/></label
			>
			<Button disabled={busy || !day || day > today} onclick={() => refresh()}
				>{tr('Pokaż dzień', 'Load day')}</Button
			>
		</div>
		{#if error}<div class="mt-3"><FormError message={error} /></div>{/if}
		{#if history}
			{const shown = $derived(history)}
			<ul role="list" class="types">
				{#each history.types as metric (metric.purpose + '/' + metric.series_id)}
					<li>
						<div class="head">
							<div>
								<h3 class="font-semibold">
									{labels[metric.purpose]}{several(metric.purpose)
										? `, ${tr('czujnik', 'sensor')} ${metric.series_id}`
										: ''}
								</h3>
								<p class="text-sm text-secondary" aria-live="polite">
									{metric.state
										? states[metric.state]
										: tr('Jeszcze nie odświeżano', 'No refresh yet')}{#if metric.checked_at}, {formatDateTime(
											metric.checked_at,
											timezone
										)}{/if}
								</p>
								{#if !metric.available}
									<p class="text-sm text-secondary">
										{tr(
											'Zapisana historia. Ten czujnik nie jest już wybrany',
											'Saved history. This sensor is no longer selected'
										)}
									</p>
								{:else if !metric.granted}
									<p class="text-sm text-secondary">
										{tr('Zgoda jest wyłączona.', 'Consent off.')}
										<Link href="/settings/privacy">{tr('Włącz zgodę', 'Turn on consent')}</Link>
									</p>
								{/if}
							</div>
							{#if metric.available && metric.granted}
								<div class="flex flex-wrap items-center gap-x-4 gap-y-1">
									<Switch
										label={tr('Codziennie', 'Daily')}
										aria-label={`${tr('Odświeżaj codziennie', 'Refresh daily')}, ${labels[metric.purpose].toLowerCase()}`}
										disabled={busy}
										bind:checked={() => metric.daily, (next) => refresh(metric, next)}
									/>
									<Button
										disabled={busy}
										aria-label={`${tr('Odśwież', 'Refresh')}, ${labels[metric.purpose].toLowerCase()}`}
										onclick={() => refresh(metric)}>{tr('Odśwież', 'Refresh')}</Button
									>
								</div>
							{/if}
						</div>
						<dl class="grid gap-3 sm:grid-cols-2">
							<div>
								<dt class="text-sm font-semibold">
									{shown.day === today
										? tr('Dziś do tej pory', 'Today so far')
										: formatDate(shown.day)}
								</dt>
								{@render summary(metric.purpose, metric.day)}
							</div>
							<div>
								<dt class="text-sm font-semibold">
									{shown.fallback
										? tr('Przyjęta noc', 'Assumed night')
										: tr('Godziny snu', 'Recorded sleep')}
									{shown.sleep_start.slice(11, 16)}–{shown.sleep_end.slice(11, 16)}
								</dt>
								{@render summary(metric.purpose, metric.sleep)}
							</div>
						</dl>
					</li>
				{/each}
			</ul>
			<Disclosure summary={tr('Jak to liczymy', 'How this is counted')}>
				<p class="text-sm text-secondary">
					{tr(
						'Odświeżenie pobiera 8 dni wybranego rodzaju danych, a codzienne działa w południe. Liczą się tylko kolejne odczyty oddalone najwyżej o 15 minut. Przerwa znaczy, że nie wiadomo, co się działo.',
						'A refresh reads 8 days of that kind of data, and the daily one runs at noon. Only consecutive readings up to 15 minutes apart count. A gap means nobody knows.'
					)}
					<Link href="/settings/privacy">{tr('Zmień zgody', 'Change consents')}</Link>
				</p>
			</Disclosure>
		{:else if busy}
			<div class="mt-4"><Skeleton rows={4} /></div>
		{/if}
	</div>
</Section>

<style>
	.types {
		margin-block: var(--sui-space-3);
	}
	.types li {
		display: grid;
		gap: var(--sui-space-3);
		padding-block: var(--sui-space-4);
	}
	.types li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	.head {
		display: flex;
		flex-wrap: wrap;
		align-items: start;
		justify-content: space-between;
		gap: var(--sui-space-2) var(--sui-space-4);
	}
</style>
