<script lang="ts">
	import { onMount } from 'svelte';
	import { Button, FormError } from '@smykla-skalski/sui';
	import { api, ApiError } from '$lib/apiClient';

	let {
		account,
		disabled,
		refresh
	}: { account: number; disabled: boolean; refresh: () => Promise<void> } = $props();
	const path = '/api/journal/telegram';
	const descriptions = {
		unavailable: 'Private Telegram check-ins are unavailable for this account.',
		disconnected: 'Pair the dedicated bot to receive private buttons.',
		pending: 'Tap Połącz in your private chat within five minutes, then refresh here.',
		paired:
			'Paired. Request a menu to rate energy from 1 to 5. Each menu replaces the previous one.',
		conflict:
			'Another consumer or a webhook is active. Disconnect and resolve the conflict before pairing again.'
	};
	type Status = keyof typeof descriptions;
	let status = $state<Status>();
	type Action = 'pair' | 'menu' | 'disconnect';
	let pending = $state<Action | 'refresh'>();
	let sending = $derived(pending === 'pair' || pending === 'menu');
	let generation = 0;
	let notice = $state('');
	let error = $state('');
	onMount(() => {
		void update();
	});
	async function update(action?: Action) {
		const request = ++generation;
		pending = action ?? 'refresh';
		notice = '';
		error = '';
		try {
			const result = action
				? await api.post<{ status: Status }>(path, { account_id: account, action })
				: await api.get<{ status: Status }>(path);
			if (request !== generation) return;
			status = result.status;
			if (action === 'menu')
				notice = 'Menu sent. Tap Cofnij ocenę in the same menu to undo within five minutes.';
		} catch (e) {
			if (request !== generation) return;
			error =
				e instanceof ApiError && e.status === 429
					? 'Please wait before retrying.'
					: 'Telegram action unconfirmed. Refresh to check the connection.';
		} finally {
			if (request === generation) pending = undefined;
		}
	}
</script>

<div class="space-y-2 border-t border-line pt-3">
	<p class="text-sm font-semibold">Private Telegram check-ins</p>
	{#if status}<p class="text-sm text-secondary" role="status">{descriptions[status]}</p>{/if}
	{#if status !== 'unavailable'}
		<p class="text-sm text-secondary">
			Telegram receives button clicks. Never reply with text. Keep details and sensitive entries in
			Doctorine.
		</p>
		<div class="flex flex-wrap gap-2">
			{#if status === 'disconnected'}
				<Button disabled={disabled || !!pending} onclick={() => update('pair')}
					>Send pairing button</Button
				>
			{:else if status === 'paired'}
				<Button disabled={disabled || !!pending} onclick={() => update('menu')}
					>Send energy menu</Button
				>
			{/if}
			<Button
				disabled={disabled || !!pending}
				onclick={async () => {
					await update();
					await refresh();
				}}>Refresh connection and entries</Button
			>
			{#if sending || (status && status !== 'disconnected')}
				<Button disabled={!sending && (disabled || !!pending)} onclick={() => update('disconnect')}
					>Disconnect Telegram</Button
				>
			{/if}
		</div>
	{/if}
	{#if notice}<p role="status">{notice}</p>{/if}
	{#if error}<FormError message={error} />{/if}
</div>
