<script lang="ts">
	import { Button, FormError, Link, Section } from '@smykla-skalski/sui';
	import { api } from '$lib/apiClient';
	import { clientStatus, type Client } from '$lib/deviceSync';

	type Total = {
		family: string;
		day: string;
		revision: number;
		coverage?: 'partial' | 'complete';
		values?: { movies?: number; watching_seconds?: number };
		withdrawn?: boolean;
	};
	const path = '/api/sync/aggregates';
	let { account, day }: { account: number; day: string } = $props();
	let total = $state<Total | null>();
	let clients = $state<Client[]>();
	let checkedAt = $state(0);
	let error = $state('');
	let busy = $state(false);
	let confirming = $state(false);
	let selection: { account: number; day: string };

	$effect(() => {
		selection = { account, day };
		total = undefined;
		clients = undefined;
		error = '';
		busy = confirming = false;
	});

	async function checkPairing() {
		if (busy) return;
		const current = selection;
		busy = true;
		error = '';
		total = undefined;
		clients = undefined;
		confirming = false;
		try {
			const rows = await api.get<Client[]>('/api/sync/clients');
			if (current !== selection) return;
			checkedAt = Date.now();
			clients = rows.filter(
				(client) =>
					client.account_id === current.account &&
					Object.keys(client.scopes).length === 1 &&
					client.scopes.movies > 0
			);
		} catch {
			if (current === selection) error = 'Movie client details unavailable. Check Device sync.';
		} finally {
			if (current === selection) busy = false;
		}
	}

	async function update(withdraw = false) {
		if (busy || !day) return;
		const current = selection;
		const previous = total;
		busy = true;
		confirming = false;
		clients = undefined;
		total = undefined;
		error = '';
		try {
			if (withdraw && previous) {
				await api.post(path, {
					account_id: current.account,
					aggregate: {
						family: 'movies',
						day: current.day,
						revision: previous.revision + 1,
						withdrawn: true
					}
				});
				if (current !== selection) return;
			}
			const rows = await api.get<Total[]>(path, {
				query: { family: 'movies', from: current.day, to: current.day, account_id: current.account }
			});
			if (current === selection) {
				total = rows.find((row) => row.family === 'movies' && row.day === current.day) ?? null;
			}
		} catch {
			if (current === selection)
				error = withdraw
					? 'Withdrawal unconfirmed. Refresh movie totals before trying again.'
					: 'Movie totals unavailable. Try again later.';
		} finally {
			if (current === selection) busy = false;
		}
	}

	function duration(seconds: number | undefined) {
		if (seconds === undefined) return 'Unavailable';
		return Math.floor(seconds / 60) + ' min ' + (seconds % 60) + ' s';
	}
</script>

<Section title="Jellyfin movies">
	<div class="space-y-3 text-sm">
		<p class="text-secondary">
			The local client counts each movie once per day while it runs. Restarting observation can
			count the same movie again. Watching time excludes pauses and gaps.
			<Link href="/settings">Pair or revoke a client in Device sync</Link>
		</p>
		<div class="flex flex-wrap gap-2">
			<Button disabled={!day || busy} onclick={() => update()}>Refresh movie totals</Button>
			<Button disabled={busy} onclick={checkPairing}>Check movie pairing</Button>
		</div>
		{#if clients}
			{#each clients as client (client.id)}
				<p>
					Account {account} · Client #{client.id} · Movies consent revision {client.scopes.movies}
					· {clientStatus(client, checkedAt)} · Cursor {client.cursor}
				</p>
			{:else}
				<p>No movies-only client. Approve a separate client for Jellyfin movie totals.</p>
			{/each}
		{/if}
		{#if error}
			<FormError message={error} />
		{:else if busy}
			<p role="status">Checking…</p>
		{:else if total === null}
			<p role="status">No movie totals recorded for this day.</p>
		{:else if total?.withdrawn}
			<p role="status">Movie totals withdrawn for this day.</p>
		{:else if total}
			<dl class="flex flex-wrap gap-6">
				<div>
					<dt>Observed playbacks</dt>
					<dd>{total.values?.movies ?? 'Unavailable'}</dd>
				</div>
				<div>
					<dt>Watching time</dt>
					<dd>{duration(total.values?.watching_seconds)}</dd>
				</div>
				<div>
					<dt>Coverage</dt>
					<dd>
						{total.values?.movies === undefined && total.coverage === 'complete'
							? 'Complete'
							: 'Partial'}
					</dd>
				</div>
			</dl>
			{#if confirming}
				<p>Withdraw movie totals for {day}? This day cannot be synced again.</p>
				<Button onclick={() => update(true)}>Confirm withdrawal</Button>
				<Button onclick={() => (confirming = false)}>Cancel</Button>
			{:else}
				<Button onclick={() => (confirming = true)}>Withdraw movie totals</Button>
			{/if}
		{/if}
	</div>
</Section>
