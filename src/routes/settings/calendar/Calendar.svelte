<script lang="ts">
	import { getLocalTimeZone, today } from '@internationalized/date';
	import { onMount } from 'svelte';
	import { Button, Link, FormError, Section, PageHeader } from '@smykla-skalski/sui';
	import { api } from '$lib/apiClient';
	import { clientStatus, enabledScopes, type Client } from '$lib/deviceSync';

	interface Day {
		day: string;
		revision: number;
		coverage?: 'complete' | 'partial';
		withdrawn?: boolean;
		values?: { meetings?: number; busy_seconds?: number; leave?: number; workday?: number };
	}

	let { account }: { account: number } = $props();
	let from = $state('');
	let to = $state('');
	let days = $state<Day[]>();
	let pending = $state<Day>();
	let busy = $state(false);
	let error = $state('');
	let clients = $state<Client[]>();

	onMount(() => {
		const now = today(getLocalTimeZone());
		from = now.subtract({ days: 6 }).toString();
		to = now.toString();
	});

	function flag(value?: number) {
		return value === 1 ? 'Yes' : value === 0 ? 'No' : 'Unknown';
	}

	async function pairings() {
		busy = true;
		clients = undefined;
		error = '';
		try {
			const revision = enabledScopes(await api.get('/api/consents')).calendar;
			const list = await api.get<Client[]>('/api/sync/clients');
			clients = list.filter(
				(client) =>
					client.account_id === account &&
					revision &&
					client.scopes.calendar === revision &&
					Object.keys(client.scopes).length === 1 &&
					clientStatus(client, Date.now()) === 'Paired'
			);
		} catch {
			error = 'Cannot check calendar clients. Verify the signed-in account and refresh.';
		} finally {
			busy = false;
		}
	}

	async function review(withdraw?: Day) {
		if (busy || !from || !to || from > to) return;
		busy = true;
		error = '';
		pending = undefined;
		days = undefined;
		try {
			if (withdraw) {
				await api.post('/api/sync/aggregates', {
					account_id: account,
					aggregate: {
						family: 'calendar',
						day: withdraw.day,
						revision: withdraw.revision + 1,
						withdrawn: true
					}
				});
			}
			const totals = await api.get<Day[]>('/api/sync/aggregates', {
				query: { family: 'calendar', from, to }
			});
			const owner = await api.get<{ id: number }>('/api/auth/me');
			if (owner.id !== account) throw new Error();
			days = totals;
		} catch {
			error =
				'Calendar update unconfirmed. Verify the signed-in account and refresh before retrying.';
		} finally {
			busy = false;
		}
	}
</script>

<section class="space-y-6">
	<PageHeader title="Google Calendar" />
	<Section title="Connect a Mac">
		<div class="space-y-3 text-sm">
			<p>
				Collection is off by default. Allow Google Calendar totals, then approve a dedicated client
				with only that purpose. Keep its device key separate from other clients.
			</p>
			<div class="flex flex-wrap gap-4">
				<Link href="/journal#consent">Manage calendar consent</Link>
				<Link href="/settings">Pair or revoke in Device sync</Link>
			</div>
			<Button disabled={busy} onclick={pairings}>Show active calendar-only clients</Button>
			{#if clients}
				{#each clients as client (client.id)}
					<p>
						Account {account} · Client #{client.id} · Consent revision {client.scopes.calendar} · Cursor
						{client.cursor} · Expires {new Date(client.expires_at).toISOString().slice(0, 19)}Z
					</p>
				{:else}
					<p>No active calendar-only client with current consent.</p>
				{/each}
			{/if}
			<p>
				On your Mac, grant Google read-only access and choose calendars. Preview busy time,
				meetings, leave and workdays before uploading. Google access and event details stay on the
				Mac.
			</p>
			<p>
				To disconnect, stop the Mac client, revoke its number in Device sync, erase its local queue
				and remove the app in Google Account connections. Previously uploaded days stay here.
			</p>
		</div>
	</Section>
	<Section title="Saved calendar totals">
		<div class="space-y-4">
			<fieldset
				disabled={busy}
				class="flex flex-wrap items-end gap-3"
				oninput={() => {
					days = undefined;
					pending = undefined;
				}}
			>
				<label class="field-label"
					>From<input class="native-field" type="date" bind:value={from} /></label
				>
				<label class="field-label"
					>Through<input class="native-field" type="date" bind:value={to} /></label
				>
				<Button disabled={busy || !from || !to || from > to} onclick={() => review()}
					>Review totals</Button
				>
			</fieldset>
			{#if error}<FormError message={error} />{/if}
			{#if days}
				<p class="text-sm text-secondary">
					Missing days and unknown fields have no observation. A zero is an observed value.
				</p>
				{#each days as day (day.day)}
					<div class="space-y-2 border-t border-line pt-3 text-sm">
						<h3 class="font-semibold">{day.day} · Revision {day.revision}</h3>
						{#if day.withdrawn}<p>Withdrawn</p>
						{:else}
							<p>
								{day.coverage === 'complete' ? 'Complete' : 'Partial'} · Meetings {day.values
									?.meetings ?? 'Unknown'} · Busy seconds {day.values?.busy_seconds ?? 'Unknown'}
							</p>
							<p>Leave {flag(day.values?.leave)} · Workday {flag(day.values?.workday)}</p>
							{#if pending === day}
								<p>
									Withdrawal is final for this day. Previous revisions remain in account export.
								</p>
								<Button onclick={() => review(day)}>Confirm withdrawal</Button>
								<Button onclick={() => (pending = undefined)}>Cancel</Button>
							{:else}
								<Button
									disabled={busy}
									aria-label={'Withdraw ' + day.day}
									onclick={() => (pending = day)}>Withdraw</Button
								>
							{/if}
						{/if}
					</div>
				{:else}
					<p role="status">No saved calendar totals for these dates.</p>
				{/each}
			{/if}
		</div>
	</Section>
</section>
