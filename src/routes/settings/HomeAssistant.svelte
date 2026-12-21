<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '$lib/apiClient';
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
	<section
		class="space-y-4 rounded-md border border-surface-200 bg-white p-4"
		aria-label="Home Assistant"
	>
		<h2 class="text-lg font-semibold">Home Assistant · Room CO₂</h2>
		{#if error}<p role="alert" class="text-sm text-error-700">{error}</p>{/if}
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
					<p class="text-sm text-surface-700">
						Sync reads the last eight days for these rooms only: {connection.rooms.join(', ')}.
					</p>
					<div class="flex flex-wrap items-end gap-3">
						{#if connection.connected || !connection.saved}
							<label class="label">
								<span class="text-sm font-semibold">Sleeping room</span>
								<select class="select" bind:value={room}>
									<option disabled value="">Select a room</option>
									{#each connection.rooms as id (id)}<option value={id}>{id}</option>{/each}
								</select>
							</label>
						{/if}
						{#if connection.connected}
							<label class="label">
								<span class="text-sm font-semibold">From wake date</span>
								<input class="input" type="date" bind:value={day} max={connection.today} />
							</label>
							<button
								type="button"
								class="btn preset-tonal-primary-500"
								disabled={!room || !day || day > connection.today}
								onclick={() =>
									refresh(() => api.patch(homeAssistant + '/room', { room_id: room, day }))}
								>Save room</button
							>
							<button
								type="button"
								class="btn preset-filled-primary-500"
								onclick={() => refresh(() => api.post(homeAssistant + '/sync'))}
								>{busy ? 'Updating…' : 'Sync history'}</button
							>
							<button
								type="button"
								class="btn preset-tonal-surface"
								onclick={() => refresh(() => api.post(homeAssistant + '/disconnect'))}
								>Disconnect</button
							>
						{:else}
							<button
								type="button"
								class="btn preset-filled-primary-500"
								disabled={!room}
								onclick={() =>
									refresh(() => api.post(homeAssistant + '/connect', { room_id: room }))}
								>{connection.saved ? 'Reconnect' : 'Connect'}</button
							>
						{/if}
					</div>
				{:else}
					<p class="text-sm">The server configuration changed. Restore it to resume syncing.</p>
				{/if}
				{#if connection.saved}
					<p class="text-sm text-surface-700">
						Disconnecting keeps your history. Removal deletes all imported room readings and room
						choices.
					</p>
					{#if confirmDelete}
						<button
							type="button"
							class="btn preset-filled-error-500"
							onclick={() => refresh(() => api.del(homeAssistant))}>Confirm removal</button
						>
						<button type="button" class="btn" onclick={() => (confirmDelete = false)}>Cancel</button
						>
					{:else}
						<button
							type="button"
							class="btn preset-tonal-error-500"
							onclick={() => (confirmDelete = true)}>Remove imported data</button
						>
					{/if}
				{/if}
			</fieldset>
			{#if nights.length}
				<h3 class="font-semibold">Last seven nights</h3>
				<p class="text-sm text-surface-700">
					Coverage counts intervals between valid readings up to 15 minutes apart. The time-weighted
					average uses covered time only. Peaks include isolated readings. Nights without recorded
					sleep use a 22:00–07:00 fallback.
				</p>
				<ul class="divide-y divide-surface-200 text-sm">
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
	</section>
{/if}
