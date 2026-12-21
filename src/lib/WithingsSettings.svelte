<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '$lib/apiClient';

	type Status = {
		available: boolean;
		connected: boolean;
		denied: boolean;
		incomplete: number;
		retry_at: string | null;
		last_update: number;
		more: boolean;
	};
	const path = '/api/withings';
	let settings = $state<Status>();
	let busy = $state(false);
	let confirmRemoval = $state(false);
	let error = $state('');
	let notice = $state('');

	async function refresh() {
		settings = await api.get<Status>(path);
	}

	onMount(() => {
		if (new URLSearchParams(window.location.search).get('withings') === 'failed') {
			error = 'Withings authorization failed. Try connecting again.';
		}
		refresh().catch(() => (error = 'Cannot load Withings settings.'));
	});

	async function change(action: 'connect' | 'sync' | 'remove') {
		busy = true;
		error = notice = '';
		try {
			if (action === 'connect') {
				const { url } = await api.post<{ url: string }>(path + '/connect');
				window.location.assign(url);
				return;
			}
			if (action === 'sync') {
				await api.post(path + '/sync');
			} else {
				const { revoked } = await api.del<{ revoked: boolean }>(path);
				confirmRemoval = false;
				notice = revoked
					? 'Withings disconnected and imported readings removed.'
					: 'Local readings and credentials removed. Revoke Doctorine access in Withings too.';
			}
		} catch {
			error =
				action === 'sync'
					? 'Sync failed. Check the connection and retry.'
					: 'Cannot confirm the change. Check your connection.';
		} finally {
			await refresh().catch(() => (error = 'Reload to check the Withings connection.'));
			if (action === 'sync' && !error && !settings?.more) notice = 'Withings sync complete.';
			busy = false;
		}
	}
</script>

{#if settings?.available || settings?.connected || error || notice}
	<section
		class="space-y-3 rounded-md border border-surface-200 bg-white p-4"
		aria-label="Withings blood pressure"
	>
		<h2 class="font-semibold">Withings blood pressure</h2>
		{#if settings?.connected}
			{#if settings.denied}
				<p>Access denied. Disconnect and reconnect to authorize Withings again.</p>
			{:else if !settings.available}
				<p>Withings sync is disabled on this server.</p>
			{:else}
				<p class="text-sm text-surface-700">
					{#if settings.more}
						Progress saved. Continue syncing to import the rest of your readings.
					{:else if settings.last_update}
						Last sync on {new Date(settings.last_update * 1000).toLocaleString()}
					{:else}
						Connected. Sync to import your blood pressure history.
					{/if}
				</p>
				{#if settings.retry_at}
					<p>Retry after {new Date(settings.retry_at).toLocaleString()}.</p>
				{/if}
			{/if}
			{#if settings.incomplete}
				<p role="status">Last sync skipped {settings.incomplete} incomplete or invalid groups.</p>
			{/if}
			{#if confirmRemoval}
				<p>Remove all blood pressure readings imported from Withings? Manual entries will stay.</p>
				<button class="btn preset-filled-error-500" disabled={busy} onclick={() => change('remove')}
					>Disconnect and remove readings</button
				>
				<button class="btn" disabled={busy} onclick={() => (confirmRemoval = false)}>Cancel</button>
			{:else}
				{#if settings.available && !settings.denied}
					<button
						class="btn preset-filled-primary-500"
						disabled={busy}
						onclick={() => change('sync')}
						>{settings.more ? 'Continue sync' : 'Sync blood pressure'}</button
					>
				{/if}
				<button
					class="btn preset-tonal-primary-500"
					disabled={busy}
					onclick={() => (confirmRemoval = true)}>Disconnect Withings</button
				>
			{/if}
		{:else if settings?.available}
			<p class="text-sm text-surface-700">
				Connect your account, then sync on demand to import paired blood pressure readings.
			</p>
			<button
				class="btn preset-filled-primary-500"
				disabled={busy}
				onclick={() => change('connect')}>Connect Withings</button
			>
		{/if}
		{#if notice}<p role="status">{notice}</p>{/if}
		{#if error}<p role="alert">{error}</p>{/if}
	</section>
{/if}
