<script lang="ts">
	import {
		Button,
		Callout,
		ConfirmDialog,
		Disclosure,
		EmptyState,
		FormError,
		Section,
		Skeleton
	} from '@smykla-skalski/sui';
	import { onMount } from 'svelte';
	import { api } from '$lib/apiClient';
	import { formatDate, formatDateTime, formatMinutes, formatNumber } from '$lib/format';
	import {
		historyState,
		homeAssistant,
		loadNights,
		weekStart,
		type Connection,
		type Night
	} from '$lib/homeAssistant';
	import { tr } from '$lib/i18n';
	import FormModal from '$lib/ui/FormModal.svelte';
	import HomeContext from './HomeContext.svelte';

	let connection = $state<Connection>();
	let nights = $state<Night[]>([]);
	let room = $state('');
	let day = $state('');
	let busy = $state(false);
	let moving = $state(false);
	let removing = $state(false);
	let error = $state('');

	const several = $derived((connection?.rooms.length ?? 0) > 1);

	async function refresh(change?: () => Promise<unknown>) {
		if (busy) return;
		busy = true;
		error = '';
		try {
			if (change) await change();
			const current = await api.get<Connection>(homeAssistant);
			connection = current;
			room = current.room_id;
			day = current.today;
			nights = [];
			if (current.saved)
				nights = (await loadNights(weekStart(current.today), current.today)).reverse();
		} catch {
			error = tr(
				'Nie udało się zaktualizować Home Assistant. Odśwież stronę, aby sprawdzić połączenie.',
				'Cannot update Home Assistant. Reload to check the connection.'
			);
		} finally {
			busy = false;
		}
	}

	async function moveRoom() {
		await refresh(() => api.patch(homeAssistant + '/room', { room_id: room, day }));
		if (error) throw new Error(error);
	}

	const covered = (night: Night) =>
		`${Math.round((100 * night.covered_seconds) / night.duration_seconds)}%`;
	const hours = (night: Night) => `${night.start.slice(11, 16)}–${night.end.slice(11, 16)}`;
	const ppm = (value: number) => `${formatNumber(Math.round(value))} ppm`;

	onMount(() => {
		void refresh();
	});
</script>

{#snippet roomField()}
	<label class="field-label">
		<span>{tr('Sypialnia', 'Sleeping room')}</span>
		<select class="native-field" bind:value={room} required>
			<option disabled value="">{tr('Wybierz pokój', 'Select a room')}</option>
			{#each connection?.rooms ?? [] as id (id)}<option value={id}>{id}</option>{/each}
		</select>
	</label>
{/snippet}

{#if connection && (connection.available || connection.saved)}
	{#if nights.length}
		<Section title={tr('CO₂ w sypialni', 'Bedroom CO₂')}>
			<ul role="list" class="nights">
				{#each nights as night (night.day)}
					<li>
						<div>
							<strong>{formatDate(night.day, 'weekday')}</strong>
							<p class="text-sm text-secondary">
								{night.fallback
									? tr('Przyjęte godziny', 'Assumed hours')
									: tr('Godziny snu', 'Sleep hours')}
								{hours(night)}{several ? `, ${night.room_id}` : ''}
							</p>
						</div>
						<div>
							{#if night.average_ppm !== null}
								<p>{tr('Średnio', 'Average')} {ppm(night.average_ppm)}</p>
							{:else}
								<p>{tr('Brak pomiarów', 'No coverage')}</p>
							{/if}
							{#if night.peak_ppm !== null}
								<p class="text-sm text-secondary">
									{tr('Najwięcej', 'Peak')}
									{ppm(night.peak_ppm)}
								</p>
							{/if}
						</div>
						<p class="text-sm text-secondary">
							{tr('Pomiary z', 'Readings for')}
							{covered(night)}
							{tr('nocy', 'of the night')}, {formatMinutes(night.covered_seconds / 60)}
						</p>
					</li>
				{/each}
			</ul>
			<Disclosure class="mt-2 max-w-3xl" summary={tr('Jak to liczymy', 'How this is counted')}>
				<p class="text-sm text-secondary">
					{tr(
						'Liczymy czas między pomiarami oddalonymi najwyżej o 15 minut. Średnia uwzględnia tylko ten czas, a najwyższa wartość także pojedyncze pomiary. Gdy nie ma zapisanego snu, bierzemy godziny 22:00–07:00.',
						'We count time between readings at most 15 minutes apart. The average uses only that time, and the peak includes single readings. Without recorded sleep we use 22:00–07:00.'
					)}
				</p>
			</Disclosure>
		</Section>
	{/if}

	<Section title={tr('Połączenie', 'Connection')}>
		<div class="grid max-w-3xl gap-4">
			{#if !connection.available}
				<Callout tone="warning"
					>{tr(
						'Zmieniły się ustawienia serwera. Synchronizacja wróci, gdy zostaną przywrócone.',
						'The server configuration changed. Restore it to resume syncing.'
					)}</Callout
				>
			{/if}
			<p aria-live="polite">
				{connection.connected ? tr('Połączone', 'Connected') : tr('Niepołączone', 'Disconnected')}.
				{#if connection.health}
					{historyState(connection.health.state)}, {formatDateTime(
						connection.health.checked_at,
						connection.timezone
					)}
				{:else}
					{tr('Jeszcze nic nie pobrano', 'No sync yet')}
				{/if}
			</p>
			{#if connection.available && connection.connected}
				<p class="text-sm text-secondary">
					{tr('Sypialnia', 'Sleeping room')}: {connection.room_id}. {tr(
						'Synchronizacja pobiera ostatnie 8 dni tylko z tych pokoi',
						'Sync reads the last 8 days for these rooms only'
					)}: {connection.rooms.join(', ')}
				</p>
			{:else if connection.available}
				<div class="max-w-xs">{@render roomField()}</div>
			{/if}
			<div class="flex flex-wrap gap-2">
				{#if connection.available && connection.connected}
					<Button
						tone="signal"
						disabled={busy}
						onclick={() => refresh(() => api.post(homeAssistant + '/sync'))}
						>{tr('Synchronizuj', 'Sync history')}</Button
					>
					<Button disabled={busy} onclick={() => (moving = true)}
						>{tr('Zmień sypialnię', 'Change the room')}</Button
					>
					<Button
						disabled={busy}
						onclick={() => refresh(() => api.post(homeAssistant + '/disconnect'))}
						>{tr('Odłącz', 'Disconnect')}</Button
					>
				{:else if connection.available}
					<Button
						tone="signal"
						disabled={busy || !room}
						onclick={() => refresh(() => api.post(homeAssistant + '/connect', { room_id: room }))}
						>{connection.saved
							? tr('Połącz ponownie', 'Reconnect')
							: tr('Połącz', 'Connect')}</Button
					>
				{/if}
				{#if connection.saved}
					<Button tone="stop-quiet" disabled={busy} onclick={() => (removing = true)}
						>{tr('Usuń pobrane dane', 'Remove imported data')}</Button
					>
				{/if}
			</div>
			{#if connection.available && connection.connected}
				<p class="text-sm text-secondary">
					{tr(
						'Odłączenie zostawia historię i zatrzymuje codzienne odświeżanie.',
						'Disconnecting keeps history and stops the daily refresh.'
					)}
				</p>
			{/if}
		</div>
	</Section>
{:else if connection}
	<EmptyState
		title={tr(
			'Home Assistant nie jest włączony na serwerze',
			'Home Assistant is not set up on the server'
		)}
		description={tr(
			'Pokazuje CO₂ w sypialni oraz temperaturę, wilgotność i światło w domu',
			'It shows bedroom CO₂ and the temperature, humidity and light at home'
		)}
		step={tr(
			'Osoba, która prowadzi serwer, musi podać adres i pokoje',
			'Whoever runs the server needs to add its address and rooms'
		)}
	/>
{:else if !error}
	<Skeleton rows={3} />
{/if}
{#if error && !moving}<div class="mt-4"><FormError message={error} /></div>{/if}

{#if connection?.context}
	{#key connection}
		<HomeContext today={connection.today} timezone={connection.timezone} />
	{/key}
{/if}

<FormModal
	bind:open={moving}
	title={tr('Zmień sypialnię', 'Change the sleeping room')}
	submitLabel={tr('Zapisz pokój', 'Save room')}
	save={moveRoom}
>
	{@render roomField()}
	<label class="field-label">
		<span>{tr('Od nocy, która kończy się', 'From wake date')}</span>
		<input class="native-field" type="date" bind:value={day} max={connection?.today} required />
	</label>
</FormModal>

<ConfirmDialog
	bind:open={removing}
	title={tr('Usunąć dane z Home Assistant?', 'Remove Home Assistant data?')}
	consequence={tr(
		'Znikną pomiary z pokoi, wybór sypialni i historia warunków w domu. Tego nie da się cofnąć.',
		'This deletes room readings, the room choice and the history of conditions at home. This cannot be undone.'
	)}
	confirmLabel={tr('Usuń dane', 'Remove data')}
	tone="stop"
	onconfirm={() => refresh(() => api.del(homeAssistant))}
/>

<style>
	.nights {
		max-inline-size: 48rem;
	}
	.nights li {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: var(--sui-space-1) var(--sui-space-4);
		padding-block: var(--sui-space-3);
	}
	.nights li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	@media (max-width: 47.9375rem) {
		.nights li {
			grid-template-columns: repeat(2, minmax(0, 1fr));
		}
		.nights li > :last-child {
			grid-column: 1 / -1;
		}
	}
</style>
