<script lang="ts">
	import { getLocalTimeZone, today } from '@internationalized/date';
	import { onMount } from 'svelte';
	import {
		Button,
		ConfirmDialog,
		Disclosure,
		FactList,
		FormError,
		Link,
		Pill,
		Section
	} from '@smykla-skalski/sui';
	import { api } from '$lib/apiClient';
	import { clientStatus, enabledScopes, type Client } from '$lib/deviceSync';
	import { formatDate, formatMinutes } from '$lib/format';
	import { count, tr } from '$lib/i18n';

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
	let asking = $state(false);
	let busy = $state(false);
	let error = $state('');
	let problem = $state('');
	let clients = $state<Client[]>();

	onMount(() => {
		const now = today(getLocalTimeZone());
		from = now.subtract({ days: 6 }).toString();
		to = now.toString();
	});

	const unknown = () => tr('nie wiadomo', 'unknown');

	function flag(value?: number) {
		return value === 1 ? tr('tak', 'yes') : value === 0 ? tr('nie', 'no') : unknown();
	}

	function meetings({ values }: Day) {
		return values?.meetings === undefined
			? `${tr('Spotkania', 'Meetings')}: ${unknown()}`
			: count(values.meetings, ['spotkanie', 'spotkania', 'spotkań'], ['meeting', 'meetings']);
	}

	function busyTime({ values }: Day) {
		return `${tr('zajęty czas', 'busy time')}: ${
			values?.busy_seconds === undefined ? unknown() : formatMinutes(values.busy_seconds / 60)
		}`;
	}

	async function pairings() {
		busy = true;
		clients = undefined;
		problem = '';
		try {
			const revision = enabledScopes(await api.get('/api/consents')).calendar;
			const list = await api.get<Client[]>('/api/sync/clients');
			clients = list.filter(
				(client) =>
					client.account_id === account &&
					revision &&
					client.scopes.calendar === revision &&
					Object.keys(client.scopes).length === 1 &&
					clientStatus(client, Date.now()) === 'paired'
			);
		} catch {
			problem = tr(
				'Nie udało się sprawdzić połączonych Maców. Upewnij się, że to Twoje konto, i spróbuj ponownie.',
				'Cannot check calendar clients. Verify the signed-in account and refresh.'
			);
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
			error = tr(
				'Nie udało się potwierdzić zmiany w kalendarzu. Upewnij się, że to Twoje konto, i odśwież stronę przed kolejną próbą.',
				'Calendar update unconfirmed. Verify the signed-in account and refresh before retrying.'
			);
		} finally {
			busy = false;
		}
	}
</script>

<Section title={tr('Zapisane dni', 'Saved days')}>
	<div class="grid max-w-3xl gap-4">
		<fieldset
			disabled={busy}
			class="flex flex-wrap items-end gap-3"
			oninput={() => {
				days = undefined;
				pending = undefined;
			}}
		>
			<label class="field-label"
				><span>{tr('Od', 'From')}</span><input
					class="native-field"
					type="date"
					bind:value={from}
				/></label
			>
			<label class="field-label"
				><span>{tr('Do', 'Through')}</span><input
					class="native-field"
					type="date"
					bind:value={to}
				/></label
			>
			<Button disabled={busy || !from || !to || from > to} onclick={() => review()}
				>{tr('Pokaż dni', 'Show days')}</Button
			>
		</fieldset>
		{#if error}<FormError message={error} />{/if}
		{#if days?.length}
			<ul role="list" class="days">
				{#each days as day (day.day)}
					<li>
						<div>
							<h3 class="font-semibold">{formatDate(day.day, 'weekday')}</h3>
							{#if day.withdrawn}
								<p class="text-sm text-secondary">{tr('Wycofany', 'Withdrawn')}</p>
							{:else}
								<p>{meetings(day)}, {busyTime(day)}</p>
								<p class="text-sm text-secondary">
									{tr('Dzień wolny', 'Day off')}: {flag(day.values?.leave)}, {tr(
										'dzień roboczy',
										'workday'
									)}: {flag(day.values?.workday)}
								</p>
							{/if}
						</div>
						{#if !day.withdrawn}
							<div class="flex flex-wrap items-center gap-2">
								{#if day.coverage !== 'complete'}
									<Pill>{tr('Niepełne dane', 'Partial data')}</Pill>
								{/if}
								<Button
									disabled={busy}
									aria-label={`${tr('Wycofaj', 'Withdraw')} ${formatDate(day.day)}`}
									onclick={() => {
										pending = day;
										asking = true;
									}}>{tr('Wycofaj', 'Withdraw')}</Button
								>
							</div>
						{/if}
					</li>
				{/each}
			</ul>
		{:else if days}
			<p role="status">
				{tr('Brak zapisanych dni w tym okresie', 'No saved days in this period')}
			</p>
		{/if}
	</div>
</Section>

<Section title={tr('Jak połączyć', 'How to connect')}>
	<div class="grid max-w-3xl gap-4">
		<ol class="list-decimal space-y-2 ps-5">
			<li>
				{tr('Włącz', 'Turn on the')}
				<Link href="/settings/privacy"
					>{tr('zgodę na Kalendarz Google', 'Google Calendar consent')}</Link
				>.
			</li>
			<li>
				<Link href="/settings/connections/devices?add">{tr('Połącz Maca', 'Connect your Mac')}</Link
				>
				{tr(
					'i zaznacz tylko Kalendarz Google, bo potrzebuje osobnego klucza.',
					'and tick only Google Calendar, because it needs its own key.'
				)}
			</li>
			<li>
				{tr(
					'Wpisz na Macu klucz i numery. Możesz je sprawdzić przyciskiem poniżej.',
					'Enter the key and the numbers on the Mac. The button below shows the numbers.'
				)}
			</li>
			<li>
				{tr(
					'Pozwól na odczyt kalendarza Google, wybierz kalendarze i sprawdź podgląd przed wysłaniem.',
					'Allow read access to Google, choose calendars and check the preview before sending.'
				)}
			</li>
		</ol>
		<p class="text-sm text-secondary">
			{tr(
				'Dostęp do Google i szczegóły wydarzeń zostają na Macu.',
				'Google access and event details stay on the Mac.'
			)}
		</p>
		<div>
			<Button disabled={busy} onclick={pairings}
				>{tr('Pokaż numery dla Maca', 'Show the numbers for the Mac')}</Button
			>
		</div>
		{#if problem}<FormError message={problem} />{/if}
		{#each clients ?? [] as client (client.id)}
			<FactList
				layout="rows"
				facts={[
					{ label: tr('Numer konta', 'Account number'), value: String(account) },
					{ label: tr('Numer urządzenia', 'Device number'), value: String(client.id) },
					{ label: tr('Wersja zgody', 'Consent version'), value: String(client.scopes.calendar) },
					{ label: tr('Pozycja', 'Position'), value: String(client.cursor) },
					{
						label: tr('Klucz wygasa (UTC)', 'Key expires (UTC)'),
						value: new Date(client.expires_at).toISOString().slice(0, 19) + 'Z',
						mono: true
					}
				]}
			/>
		{/each}
		{#if clients?.length === 0}
			<p role="status">
				{tr(
					'Żaden Mac nie jest połączony tylko z Kalendarzem Google.',
					'No Mac is connected for Google Calendar only.'
				)}
			</p>
		{/if}
		<Disclosure summary={tr('Jak odłączyć', 'How to disconnect')}>
			<ol class="list-decimal space-y-2 ps-5">
				<li>{tr('Zatrzymaj program na Macu.', 'Stop the program on the Mac.')}</li>
				<li>
					{tr('Odłącz jego numer w', 'Disconnect its number in')}
					<Link href="/settings/connections/devices"
						>{tr('połączonych urządzeniach', 'connected devices')}</Link
					>.
				</li>
				<li>
					{tr(
						'Usuń dane programu z Maca i odbierz mu dostęp w ustawieniach konta Google.',
						'Erase the program’s data on the Mac and remove its access in your Google Account.'
					)}
				</li>
			</ol>
			<p class="mt-2 text-sm text-secondary">
				{tr('Dni wysłane wcześniej zostają w Doctorine.', 'Days sent before stay in Doctorine.')}
			</p>
		</Disclosure>
	</div>
</Section>

<ConfirmDialog
	bind:open={asking}
	title={pending
		? `${tr('Wycofać', 'Withdraw')} ${formatDate(pending.day)}?`
		: tr('Wycofać ten dzień?', 'Withdraw this day?')}
	consequence={tr(
		'Tego dnia nie da się zapisać ponownie. Wcześniejsze wersje zostają w kopii danych konta.',
		'This day cannot be saved again. Earlier versions stay in your account export.'
	)}
	confirmLabel={tr('Wycofaj dzień', 'Withdraw day')}
	tone="stop"
	onconfirm={() => review(pending)}
/>

<style>
	.days li {
		display: flex;
		flex-wrap: wrap;
		align-items: start;
		justify-content: space-between;
		gap: var(--sui-space-2) var(--sui-space-4);
		padding-block: var(--sui-space-3);
	}
	.days li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
</style>
