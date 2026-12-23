<script lang="ts">
	import { onMount } from 'svelte';
	import { Button, FormError, Link, Section } from '@smykla-skalski/sui';
	import { api } from '$lib/apiClient';
	import { clientStatus, enabledScopes, purposes, type Client } from '$lib/deviceSync';

	let { account }: { account: number } = $props();
	let clients = $state<Client[]>([]);
	let scopes = $state<Record<string, number> | null>(null);
	let selected = $state<string[]>([]);
	let created = $state<(Client & { token: string }) | null>(null);
	let busy = $state(true);
	let error = $state('');
	let now = $state(Date.now());

	onMount(() => {
		void refresh();
	});

	async function refresh() {
		busy = true;
		error = '';
		selected = [];
		scopes = null;
		try {
			clients = await api.get<Client[]>('/api/sync/clients');
			now = Date.now();
			scopes = enabledScopes(await api.get('/api/consents'));
		} catch {
			error = 'Cannot refresh device settings. Check the client list before retrying.';
		} finally {
			busy = false;
		}
	}

	async function pair() {
		const approved = scopes;
		if (!approved || busy || !selected.length || created) return;
		busy = true;
		try {
			created = await api.post('/api/sync/clients', {
				account_id: account,
				scopes: Object.fromEntries(selected.map((key) => [key, approved[key]]))
			});
			await refresh();
		} catch {
			await refresh();
			error =
				'Pairing unconfirmed. Revoke any unexpected client before trying again. Pairing requires HTTPS and current consent.';
		} finally {
			busy = false;
		}
	}

	async function revoke(id: number) {
		busy = true;
		if (created?.id === id) created = null;
		try {
			await api.post('/api/sync/clients/revoke', { account_id: account, id });
			await refresh();
		} catch {
			await refresh();
			error = 'Revocation unconfirmed. Refresh and verify the client status.';
		} finally {
			busy = false;
		}
	}
</script>

<Section title="Device sync">
	<div class="space-y-4">
		<p class="text-sm text-secondary">
			Allow a trusted client to upload for 30 days. Each client needs its own key. It cannot read
			history or change manual entries. Journal uploads exclude free text and sensitive ratings.
		</p>
		<Link href="/journal#consent">Choose allowed purposes in consent settings</Link>
		<fieldset disabled={busy || !!created} class="space-y-2">
			<legend class="text-sm font-semibold">Allow this client to upload</legend>
			{#if scopes === null}
				<p class="text-sm" role="status">
					{busy ? 'Checking consent…' : 'Consent status unavailable.'}
				</p>
			{:else}
				{#each Object.keys(scopes) as key}
					<label class="flex items-center gap-2 text-sm"
						><input type="checkbox" value={key} bind:group={selected} />{purposes[key]}</label
					>
				{:else}
					<p class="text-sm">No purposes enabled.</p>
				{/each}
			{/if}
		</fieldset>
		<div class="flex flex-wrap gap-2">
			<Button
				tone="signal"
				disabled={busy || !scopes || !selected.length || !!created}
				onclick={pair}>Approve client</Button
			>
			<Button disabled={busy} onclick={refresh}>Refresh</Button>
		</div>
		{#if error}<FormError message={error} />{/if}
		{#if created}
			<div class="space-y-2 rounded-md border border-line p-3">
				<p>Client #{created.id} · Account {created.account_id}</p>
				<ul class="text-sm">
					{#each Object.entries(created.scopes) as [key, revision]}
						<li>{purposes[key]} · revision {revision}</li>
					{/each}
				</ul>
				<p class="text-sm">
					Enter this key only in the trusted client. It is shown once. Keep it out of messages and
					logs.
				</p>
				<code class="block select-all break-all">{created.token}</code>
				<Button onclick={() => (created = null)}>Hide key</Button>
			</div>
		{/if}
		{#each clients as client (client.id)}
			<div class="space-y-1 border-t border-line pt-3 text-sm">
				<h3 class="font-semibold">Client #{client.id} · {clientStatus(client, now)}</h3>
				<p>
					Approved {new Date(client.created_at).toLocaleString()} · Expires {new Date(
						client.expires_at
					).toLocaleString()}
				</p>
				<p>
					Last sync {client.last_sync ? new Date(client.last_sync).toLocaleString() : 'never'} · Cursor
					{client.cursor}
				</p>
				<ul>
					{#each Object.entries(client.scopes) as [key, revision]}
						<li>
							{purposes[key]} · revision {revision}{scopes && scopes[key] !== revision
								? ' · consent changed, pair again'
								: ''}
						</li>
					{/each}
				</ul>
				{#if !client.revoked_at}<Button
						disabled={busy}
						aria-label={'Revoke client ' + client.id}
						onclick={() => revoke(client.id)}>Revoke</Button
					>{/if}
			</div>
		{/each}
	</div>
</Section>
