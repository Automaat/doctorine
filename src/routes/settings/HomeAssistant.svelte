<script lang="ts">
	import { Button, FormError, Plate } from '@smykla-skalski/sui';
	import { onMount } from 'svelte';
	import { api } from '$lib/apiClient';
	import HomeContext from './HomeContext.svelte';
	import {
		homeAssistant,
		historyState,
		loadNights,
		weekStart,
		type Connection,
		type Night
	} from '$lib/homeAssistant';

	let connection = $state<Connection>();
	let nights = $state<Night[]>([]);
	let room = $state('');
	let day = $state('');
	let busy = $state(false);
	let confirmDelete = $state(false);
	let error = $state('');

	async function refresh(change?: () => Promise<unknown>) {
		if (busy) return;
		busy = true;
		error = '';
		confirmDelete = false;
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
			error = 'Cannot update Home Assistant. Reload to check the connection.';
		} finally {
			busy = false;
		}
	}

	onMount(() => {
		void refresh();
	});
</script>

{#if connection?.available || connection?.saved || error}
	<Plate title="Home Assistant · Room CO₂" aria-label="Home Assistant"
		><div class="space-y-4">
			{#if error}<FormError message={error} />{/if}
			{#if connection}
				<p class="text-sm" aria-live="polite">
					{connection.connected ? 'Connected' : 'Disconnected'} · {connection.timezone}
					{#if connection.health}
						· {historyState[connection.health.state]} at {new Date(
							connection.health.checked_at
						).toLocaleString(undefined, { timeZone: connection.timezone })}
					{:else}
						· No sync yet
					{/if}
				</p>
				<fieldset class="space-y-3" disabled={busy}>
					{#if connection.available}
						<p class="text-sm text-secondary">
							Sync reads the last eight days for these rooms only: {connection.rooms.join(', ')}.
						</p>
						<div class="flex flex-wrap items-end gap-3">
							{#if connection.connected || !connection.saved}
								<label class="field-label">
									<span class="text-sm font-semibold">Sleeping room</span>
									<select class="native-field" bind:value={room}>
										<option disabled value="">Select a room</option>
										{#each connection.rooms as id (id)}<option value={id}>{id}</option>{/each}
									</select>
								</label>
							{/if}
							{#if connection.connected}
								<label class="field-label">
									<span class="text-sm font-semibold">From wake date</span>
									<input class="native-field" type="date" bind:value={day} max={connection.today} />
								</label>
								<Button
									type="button"
									disabled={!room || !day || day > connection.today}
									onclick={() =>
										refresh(() => api.patch(homeAssistant + '/room', { room_id: room, day }))}
									>Save room</Button
								>
								<Button
									type="button"
									onclick={() => refresh(() => api.post(homeAssistant + '/sync'))}
									tone="signal">{busy ? 'Updating…' : 'Sync history'}</Button
								>
								<Button
									type="button"
									onclick={() => refresh(() => api.post(homeAssistant + '/disconnect'))}
									>Disconnect</Button
								>
							{:else}
								<Button
									type="button"
									disabled={!room}
									onclick={() =>
										refresh(() => api.post(homeAssistant + '/connect', { room_id: room }))}
									tone="signal">{connection.saved ? 'Reconnect' : 'Connect'}</Button
								>
							{/if}
						</div>
					{:else}
						<p class="text-sm">The server configuration changed. Restore it to resume syncing.</p>
					{/if}
					{#if connection.saved}
						<p class="text-sm text-secondary">
							Disconnecting keeps history and stops daily context refresh. Removal deletes imported
							room readings, room choices and optional context history.
						</p>
						{#if confirmDelete}
							<Button
								type="button"
								onclick={() => refresh(() => api.del(homeAssistant))}
								tone="stop">Confirm removal</Button
							>
							<Button type="button" onclick={() => (confirmDelete = false)}>Cancel</Button>
						{:else}
							<Button type="button" onclick={() => (confirmDelete = true)} tone="stop-quiet"
								>Remove imported data</Button
							>
						{/if}
					{/if}
				</fieldset>
				{#if nights.length}
					<h3 class="font-semibold">Last seven nights</h3>
					<p class="text-sm text-secondary">
						Coverage counts intervals between valid readings up to 15 minutes apart. The
						time-weighted average uses covered time only. Peaks include isolated readings. Nights
						without recorded sleep use a 22:00–07:00 fallback.
					</p>
					<ul class="divide-y divide-line text-sm">
						{#each nights as night (night.day)}
							<li class="grid gap-1 py-3 sm:grid-cols-3">
								<div>
									<strong>{night.day} · {night.room_id}</strong><br />{night.fallback
										? 'Fallback'
										: 'Recorded sleep'} · {night.start.slice(11, 16)}–{night.end.slice(11, 16)}
								</div>
								<div>
									Coverage {Math.round((100 * night.covered_seconds) / night.duration_seconds)}%<br
									/>{Math.round(night.covered_seconds / 60)} of {Math.round(
										night.duration_seconds / 60
									)} min
								</div>
								<div>
									{#if night.average_ppm !== null}
										Average {Math.round(night.average_ppm)} ppm
									{:else}
										<span>No coverage</span>
									{/if}
									{#if night.peak_ppm !== null}
										<br />Peak {Math.round(night.peak_ppm)} ppm
									{/if}
								</div>
							</li>
						{/each}
					</ul>
				{/if}
			{/if}
		</div></Plate
	>
{/if}
{#if connection?.context}
	{#key connection}
		<HomeContext today={connection.today} timezone={connection.timezone} />
	{/key}
{/if}
