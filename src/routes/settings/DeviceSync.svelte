<script lang="ts">
	import { onMount } from 'svelte';
	import {
		Button,
		CheckList,
		ConfirmDialog,
		CopyableLinkField,
		Disclosure,
		EmptyState,
		FactList,
		FormError,
		IconButton,
		Link,
		Modal,
		Section,
		Skeleton
	} from '@smykla-skalski/sui';
	import { api } from '$lib/apiClient';
	import {
		clientStatus,
		enabledScopes,
		isHealthKit,
		lastSync,
		purposeName,
		staleScopes,
		type Client
	} from '$lib/deviceSync';
	import { formatDate } from '$lib/format';
	import { tr } from '$lib/i18n';
	import { recentTime } from '$lib/recent';

	let {
		account,
		pairing = $bindable(false)
	}: {
		account: number;
		/** Opens the dialog that pairs a device. */
		pairing?: boolean;
	} = $props();
	let clients = $state<Client[]>();
	let scopes = $state<Record<string, number> | null>(null);
	let selected = $state<string[]>([]);
	let healthOnly = $derived(selected.some(isHealthKit));
	let created = $state<(Client & { token: string }) | null>(null);
	let copied = $state(false);
	let removing = $state<Client>();
	let asking = $state(false);
	let busy = $state(true);
	let sending = $state(false);
	let error = $state('');
	let now = $state(Date.now());

	const paired = $derived((clients ?? []).filter((c) => clientStatus(c, now) === 'paired'));
	const ended = $derived((clients ?? []).filter((c) => clientStatus(c, now) !== 'paired'));
	const kinds = $derived([
		{
			label: tr('Dziennik i aplikacje', 'Journal and apps'),
			health: false,
			keys: Object.keys(scopes ?? {}).filter((key) => !isHealthKit(key))
		},
		{
			label: tr('Zdrowie Apple na iPhonie', 'Apple Health on an iPhone'),
			health: true,
			keys: Object.keys(scopes ?? {}).filter(isHealthKit)
		}
	]);

	onMount(() => {
		void refresh();
	});

	const title = (client: Client) =>
		Object.keys(client.scopes).every(isHealthKit)
			? `iPhone ${tr('nr', 'no.')} ${client.id}`
			: `${tr('Urządzenie nr', 'Device no.')} ${client.id}`;
	const lastData = (time: string | null | undefined) =>
		time
			? `${tr('Ostatnie dane', 'Latest data')} ${recentTime(time)}`
			: tr('Nie ma jeszcze danych', 'No data yet');
	const consentVersion = (revision: number) =>
		`${tr('wersja zgody', 'consent version')} ${revision}`;
	const position = (cursor: number) => `${tr('pozycja', 'position')} ${cursor}`;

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
			error = tr(
				'Nie udało się odświeżyć urządzeń. Sprawdź listę, zanim spróbujesz ponownie.',
				'Cannot refresh device settings. Check the list before retrying.'
			);
		} finally {
			busy = false;
		}
	}

	async function pair() {
		const approved = scopes;
		if (
			!approved ||
			busy ||
			!selected.length ||
			created ||
			selected.some((key) => isHealthKit(key) !== healthOnly)
		)
			return;
		busy = sending = true;
		copied = false;
		try {
			created = await api.post('/api/sync/clients', {
				account_id: account,
				scopes: Object.fromEntries(selected.map((key) => [key, approved[key]]))
			});
			await refresh();
		} catch {
			await refresh();
			error = tr(
				'Nie udało się potwierdzić połączenia. Zanim spróbujesz ponownie, odłącz z listy nieznane urządzenia. Potrzebne są HTTPS i aktualna zgoda.',
				'Pairing unconfirmed. Before you try again, disconnect any device you do not know. Pairing needs HTTPS and current consent.'
			);
		} finally {
			busy = sending = false;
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
			error = tr(
				'Nie udało się potwierdzić odłączenia. Odśwież listę i sprawdź urządzenie.',
				'Disconnecting unconfirmed. Refresh the list and check the device.'
			);
		} finally {
			busy = false;
		}
	}

	function mayClose() {
		return (
			!created ||
			copied ||
			confirm(
				tr(
					'Klucz nie jest skopiowany i nie pokażemy go ponownie. Zamknąć?',
					'The key is not copied and will not be shown again. Close?'
				)
			)
		);
	}
</script>

{#snippet connect()}
	<Button tone="signal" onclick={() => (pairing = true)}
		>{tr('Połącz urządzenie', 'Connect a device')}</Button
	>
{/snippet}

{#snippet technical(client: Client)}
	<Disclosure inline summary={tr('Szczegóły techniczne', 'Technical details')}>
		<ul class="grid gap-1 text-sm text-secondary">
			<li>
				{tr('Połączone', 'Paired')}
				{recentTime(client.created_at)}{#if !Object.keys(client.scopes).some(isHealthKit)}, {position(
						client.cursor
					)}{/if}
			</li>
			{#each Object.entries(client.scopes) as [key, revision] (key)}
				{const stream = $derived(client.healthkit?.[key])}
				<li>
					{purposeName(key)}, {consentVersion(revision)}{#if isHealthKit(key)}, {position(
							stream?.cursor ?? 0
						)}. {lastData(stream?.last_sync)}{/if}
				</li>
			{/each}
		</ul>
	</Disclosure>
{/snippet}

{#snippet row(client: Client)}
	{const status = $derived(clientStatus(client, now))}
	{const stale = $derived(status === 'paired' ? staleScopes(client, scopes) : [])}
	<li>
		<div class="min-w-0">
			<h3 class="font-semibold">{title(client)}</h3>
			<p>{Object.keys(client.scopes).map(purposeName).join(', ')}</p>
			<p class="text-sm text-secondary">
				{#if status === 'paired'}
					{lastData(lastSync(client))}. {tr('Klucz ważny do', 'Key valid until')}
					{formatDate(client.expires_at)}
				{:else if status === 'expired'}
					{tr('Klucz wygasł', 'Key expired on')} {formatDate(client.expires_at)}
				{:else}
					{tr('Odłączone', 'Disconnected on')} {formatDate(client.revoked_at)}
				{/if}
			</p>
			{#if stale.length}
				<p class="mt-1 text-sm font-semibold text-warning">
					{tr('Zgoda się zmieniła, połącz ponownie', 'Consent changed, pair again')}: {stale
						.map(purposeName)
						.join(', ')}
				</p>
			{/if}
			{@render technical(client)}
		</div>
		{#if status !== 'revoked'}
			<Button
				class="shrink-0"
				disabled={busy}
				aria-label={`${tr('Odłącz', 'Disconnect')} ${title(client)}`}
				onclick={() => {
					removing = client;
					asking = true;
				}}>{tr('Odłącz', 'Disconnect')}</Button
			>
		{/if}
	</li>
{/snippet}

<Section
	class="max-w-3xl"
	title={tr('Połączone urządzenia', 'Connected devices')}
	count={paired.length || undefined}
>
	{#snippet actions()}
		<IconButton
			icon="refresh"
			label={tr('Odśwież listę', 'Refresh the list')}
			disabled={busy}
			onclick={refresh}
		/>
	{/snippet}
	{#if paired.length}
		<ul role="list" class="devices">
			{#each paired as client (client.id)}{@render row(client)}{/each}
		</ul>
	{:else if clients}
		<EmptyState
			title={tr('Żadne urządzenie nie jest połączone', 'No device is connected')}
			description={tr(
				'Połączony telefon lub Mac sam wyśle dane, na które pozwolisz',
				'A connected phone or Mac sends the data you allow on its own'
			)}
			action={connect}
		/>
	{:else if busy}
		<Skeleton rows={2} label={tr('Wczytuję urządzenia…', 'Loading devices…')} />
	{/if}
	{#if error && !pairing}<div class="mt-3"><FormError message={error} /></div>{/if}
	{#if ended.length}
		<Disclosure
			class="mt-3"
			summary={tr('Odłączone i wygasłe', 'Disconnected and expired')}
			hint={String(ended.length)}
		>
			<ul role="list" class="devices">
				{#each ended as client (client.id)}{@render row(client)}{/each}
			</ul>
		</Disclosure>
	{/if}
</Section>

<Section class="max-w-3xl" title={tr('Jak połączyć', 'How to connect')}>
	<ol class="steps">
		<li>
			{tr('Włącz', 'Turn on')}
			<Link href="/settings/privacy">{tr('zgody', 'consents')}</Link>
			{tr('na dane, które urządzenie ma wysyłać.', 'for the data the device should send.')}
		</li>
		<li>
			{tr(
				'Naciśnij „Połącz urządzenie”, zaznacz te dane i utwórz klucz.',
				'Press “Connect a device”, tick that data and create a key.'
			)}
		</li>
		<li>
			{tr(
				'Wpisz klucz i numery w aplikacji Doctorine na telefonie lub Macu.',
				'Enter the key and the numbers in the Doctorine app on your phone or Mac.'
			)}
		</li>
	</ol>
	<p class="mt-3 text-sm text-secondary">
		{tr(
			'Klucz działa 30 dni i pozwala tylko wysyłać dane. Urządzenie nie widzi Twojej historii i nie zmienia ręcznych wpisów. Wysłane wpisy dziennika nie zawierają tekstu ani oceny libido.',
			'A key works for 30 days and only sends data. The device cannot see your history or change entries made by hand. Journal entries it sends hold no text and no libido rating.'
		)}
	</p>
</Section>

<Modal
	bind:open={pairing}
	title={created
		? tr('Klucz jest gotowy', 'Your key is ready')
		: tr('Połącz urządzenie', 'Connect a device')}
	description={created
		? tr(
				'Przepisz te dane do aplikacji na urządzeniu. Klucza nie pokażemy ponownie.',
				'Enter these in the app on the device. The key will not be shown again.'
			)
		: tr('Zaznacz, co urządzenie może wysyłać', 'Tick what the device may send')}
	busy={sending}
	error={error || undefined}
	beforeClose={mayClose}
	onclose={() => (created = null)}
>
	{#if created}
		<div class="grid gap-4">
			<CopyableLinkField
				autofocus
				label={tr('Klucz', 'Key')}
				hint={tr(
					'Wpisz go tylko w swoim urządzeniu, nie wysyłaj w wiadomościach',
					'Enter it only on your own device and keep it out of messages'
				)}
				value={created.token}
				copyLabel={tr('Kopiuj klucz', 'Copy the key')}
				oncopied={() => (copied = true)}
			/>
			<FactList
				layout="rows"
				facts={[
					{ label: tr('Numer konta', 'Account number'), value: String(created.account_id) },
					{ label: tr('Numer urządzenia', 'Device number'), value: String(created.id) },
					...Object.entries(created.scopes).map(([key, revision]) => ({
						label: purposeName(key),
						value: consentVersion(revision)
					}))
				]}
			/>
		</div>
	{:else if scopes === null}
		<p role="status">
			{busy
				? tr('Sprawdzam zgody…', 'Checking consent…')
				: tr('Nie udało się sprawdzić zgód.', 'Consent status unavailable.')}
		</p>
	{:else if Object.keys(scopes).length}
		<div class="grid gap-5">
			{#each kinds as { label, health, keys } (health)}
				{#if keys.length}
					<CheckList
						{label}
						disabled={busy}
						options={keys.map((key) => ({
							value: key,
							label: purposeName(key),
							disabled: selected.length > 0 && health !== healthOnly
						}))}
						bind:value={
							() => selected.filter((key) => isHealthKit(key) === health),
							(next) => (selected = next)
						}
					/>
				{/if}
			{/each}
			{#if kinds.every(({ keys }) => keys.length)}
				<p class="text-sm text-secondary">
					{tr(
						'Zdrowie Apple potrzebuje osobnego klucza. Każdy rodzaj danych potwierdzisz jeszcze na iPhonie.',
						'Apple Health needs its own key. You confirm each kind of data once more on the iPhone.'
					)}
				</p>
			{/if}
		</div>
	{:else}
		<p>
			{tr('Żadna zgoda nie jest włączona.', 'No consent is turned on.')}
			<Link href="/settings/privacy">{tr('Wybierz zgody', 'Choose consents')}</Link>
		</p>
	{/if}
	{#snippet footer()}
		{#if created}
			<Button tone="signal" onclick={() => (pairing = false)}>{tr('Gotowe', 'Done')}</Button>
		{:else}
			<Button disabled={sending} onclick={() => (pairing = false)}>{tr('Anuluj', 'Cancel')}</Button>
			<Button tone="signal" disabled={busy || !scopes || !selected.length} onclick={pair}
				>{tr('Utwórz klucz', 'Create key')}</Button
			>
		{/if}
	{/snippet}
</Modal>

<ConfirmDialog
	bind:open={asking}
	title={removing
		? `${tr('Odłączyć', 'Disconnect')} ${title(removing)}?`
		: tr('Odłączyć urządzenie?', 'Disconnect the device?')}
	consequence={tr(
		'Urządzenie przestanie wysyłać dane, a zapisane dane zostaną. Ponowne połączenie wymaga nowego klucza.',
		'The device stops sending data and what is saved stays. Connecting it again needs a new key.'
	)}
	confirmLabel={tr('Odłącz urządzenie', 'Disconnect device')}
	tone="stop"
	onconfirm={async () => {
		if (removing) await revoke(removing.id);
	}}
/>

<style>
	.devices > li {
		display: flex;
		align-items: start;
		justify-content: space-between;
		gap: var(--sui-space-4);
		padding-block: var(--sui-space-3);
	}
	.devices > li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	.steps {
		display: grid;
		gap: var(--sui-space-2);
		padding-inline-start: 1.25rem;
		list-style: decimal;
	}
</style>
