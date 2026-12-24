<script module lang="ts">
	export type Connection = {
		timezone: string;
		metrics: string[] | null;
		expires_at: string | null;
		last_sync: string | null;
		active: boolean;
	};
</script>

<script lang="ts">
	import {
		Button,
		Callout,
		CheckList,
		ConfirmDialog,
		CopyableLinkField,
		Disclosure,
		FactList,
		Field,
		FormError,
		Modal,
		Section,
		Skeleton,
		toast
	} from '@smykla-skalski/sui';
	import { onMount } from 'svelte';
	import { api } from '$lib/apiClient';
	import { formatDate } from '$lib/format';
	import { tr } from '$lib/i18n';
	import { recentTime } from '$lib/recent';

	const uid = $props.id();
	const base = '/api/health-export';
	const options = $derived([
		{ value: 'step_count', label: tr('Kroki', 'Steps') },
		{ value: 'active_energy', label: tr('Aktywne kalorie', 'Active energy') },
		{ value: 'apple_exercise_time', label: tr('Czas ćwiczeń', 'Exercise time') },
		{ value: 'sleep_analysis', label: tr('Sen', 'Sleep') },
		{ value: 'weight_body_mass', label: tr('Masa ciała', 'Weight') },
		{ value: 'blood_pressure', label: tr('Ciśnienie', 'Blood pressure') }
	]);
	const metricNames = (metrics: string[] | null) =>
		options
			.filter(({ value }) => metrics?.includes(value))
			.map(({ label }) => label)
			.join(', ');

	let settings = $state<Connection>();
	let zone = $state('');
	let selected = $state<string[]>([]);
	let origin = $state('');
	let token = $state('');
	let copied = $state(false);
	let busy = $state(false);
	let issuing = $state(false);
	let error = $state('');
	let ending = $state<'token' | 'settings'>('token');
	let asking = $state(false);
	let files = $state<FileList>();

	const secure = $derived(origin.startsWith('https://'));
	const reload = () =>
		tr(
			'Nie udało się potwierdzić zmiany. Odśwież stronę i sprawdź ustawienia.',
			'Cannot confirm the change. Reload to check your settings.'
		);

	function display(data: Connection) {
		settings = data;
		zone = data.timezone || Intl.DateTimeFormat().resolvedOptions().timeZone;
		selected = data.metrics ?? [];
	}

	async function refresh() {
		display(await api.get<Connection>(base + '/settings'));
	}

	onMount(() => {
		origin = window.location.origin;
		refresh().catch(
			() =>
				(error = tr(
					'Nie udało się wczytać ustawień Health Auto Export.',
					'Cannot load Health Auto Export settings.'
				))
		);
	});

	async function change(action: 'issue' | 'token' | 'settings' | 'repair') {
		busy = true;
		token = error = '';
		copied = false;
		try {
			if (action === 'issue') {
				const { token: secret, ...data } = await api.post<Connection & { token: string }>(
					base + '/settings',
					{ metrics: selected, timezone: zone }
				);
				display(data);
				token = secret;
			} else if (action === 'repair') {
				const file = files?.[0];
				if (!file || file.size > 262144) {
					error = tr(
						'Wybierz plik JSON z sumami dziennymi, do 256 KB.',
						'Choose a daily JSON file up to 256 KB.'
					);
					return;
				}
				const result = await fetch(base + '/repair', {
					method: 'POST',
					headers: { 'content-type': 'application/json' },
					body: file
				});
				if (!result.ok) {
					error = tr(
						'Plik nie pasuje. Sprawdź wybrane dane, strefę czasową i to, czy zawiera sumy dzienne.',
						'Repair rejected. Check the selected data, time zone and that the file holds daily totals.'
					);
					return;
				}
				files = undefined;
				toast({ title: tr('Sumy dzienne poprawione', 'Daily totals imported') });
			} else {
				await api.del(base + '/' + action);
				await refresh();
				toast({
					title:
						action === 'token'
							? tr('Telefon odłączony, dane zostały', 'Phone disconnected, imported data kept')
							: tr('Dane z telefonu usunięte', 'Health Auto Export data deleted')
				});
			}
		} catch {
			error = reload();
		} finally {
			busy = false;
		}
	}

	function ask(action: 'token' | 'settings') {
		ending = action;
		asking = true;
	}

	function mayClose() {
		return (
			!token ||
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

{#if settings}
	{#if settings.expires_at}
		<Section title={tr('Połączony telefon', 'Connected phone')}>
			<div class="max-w-3xl">
				<FactList
					layout="rows"
					facts={[
						{
							label: tr('Ostatnie dane', 'Latest data'),
							value: settings.last_sync
								? recentTime(settings.last_sync)
								: tr('Nie ma jeszcze danych', 'No data yet')
						},
						{ label: tr('Wysyła', 'Sends'), value: metricNames(settings.metrics) },
						{
							label: tr('Klucz', 'Key'),
							value: settings.active
								? `${tr('Ważny do', 'Valid until')} ${formatDate(settings.expires_at)}`
								: tr(
										'Nieważny. Utwórz nowy, aby wznowić.',
										'Not valid. Create a new one to resume.'
									)
						}
					]}
				/>
				<div class="mt-4 flex flex-wrap gap-2">
					<Button disabled={busy || !secure} onclick={() => (issuing = true)}
						>{settings.active
							? tr('Wymień klucz', 'Replace the key')
							: tr('Utwórz nowy klucz', 'Create a new key')}</Button
					>
					{#if settings.active}
						<Button disabled={busy} onclick={() => ask('token')}
							>{tr('Odłącz telefon', 'Disconnect the phone')}</Button
						>
					{/if}
					<Button disabled={busy} onclick={() => ask('settings')} tone="stop-quiet"
						>{tr('Usuń dane z telefonu', 'Delete phone data')}</Button
					>
				</div>
			</div>
		</Section>
	{/if}

	<Section title={tr('Jak połączyć', 'How to connect')}>
		<div class="grid max-w-3xl gap-5">
			{#if !secure}
				<Callout tone="warning"
					>{tr(
						'Otwórz Doctorine przez HTTPS, aby utworzyć klucz i wysyłać dane z telefonu.',
						'Open Doctorine over HTTPS to create a key and send data from the phone.'
					)}</Callout
				>
			{/if}
			<ol class="list-decimal space-y-4 ps-5">
				<li>
					{tr(
						'Zainstaluj na iPhonie aplikację Health Auto Export.',
						'Install the Health Auto Export app on your iPhone.'
					)}
				</li>
				<li>
					{tr(
						'Utwórz klucz i wybierz, co telefon może wysyłać.',
						'Create a key and choose what the phone may send.'
					)}
					{#if !settings.expires_at}
						<div class="mt-2">
							<Button tone="signal" disabled={busy || !secure} onclick={() => (issuing = true)}
								>{tr('Utwórz klucz', 'Create a key')}</Button
							>
						</div>
					{/if}
				</li>
				<li>
					{tr(
						'W aplikacji dodaj automatyzację REST API. Ustaw Health Metrics, JSON, Version 2 i zakres Yesterday.',
						'In the app add a REST API automation. Set Health Metrics, JSON, Version 2 and the Yesterday range.'
					)}
				</li>
				<li>
					{tr(
						'Dodaj nagłówek Authorization i wklej do niego klucz.',
						'Add an Authorization header and paste the key into it.'
					)}
				</li>
				<li>
					{tr(
						'Dla kroków, kalorii, ćwiczeń i snu włącz Summarize Data z podziałem na dni i wpisz adres:',
						'For steps, energy, exercise and sleep turn Summarize Data on, grouped by day, and enter this address:'
					)}
					<CopyableLinkField
						class="mt-2"
						aria-label={tr('Adres dla sum dziennych', 'Address for daily totals')}
						value={`${origin}${base}/daily`}
						copyLabel={tr('Kopiuj adres dla sum dziennych', 'Copy the address for daily totals')}
					/>
				</li>
				<li>
					{tr(
						'Dla masy ciała i ciśnienia dodaj drugą automatyzację, wyłącz Summarize Data i wpisz adres:',
						'For weight and blood pressure add a second automation, turn Summarize Data off and enter this address:'
					)}
					<CopyableLinkField
						class="mt-2"
						aria-label={tr('Adres dla pojedynczych pomiarów', 'Address for single readings')}
						value={`${origin}${base}/individual`}
						copyLabel={tr(
							'Kopiuj adres dla pojedynczych pomiarów',
							'Copy the address for single readings'
						)}
					/>
				</li>
				<li>
					{tr(
						'Uruchom obie automatyzacje ręcznie przy odblokowanym telefonie i sprawdź tutaj datę ostatnich danych.',
						'Run both automations by hand with the phone unlocked and check the latest data date here.'
					)}
				</li>
			</ol>
			<div>
				<Disclosure summary={tr('Gdy brakuje dni', 'When days are missing')}>
					<p class="text-sm text-secondary">
						{tr(
							'iPhone może opóźnić wysyłanie w tle. Odblokuj telefon i uruchom automatyzację ręcznie dla brakujących dni. Te same dane można wysłać wiele razy.',
							'An iPhone can delay background runs. Unlock it and run the automation by hand for the missing days. Sending the same data again is safe.'
						)}
					</p>
				</Disclosure>
				{#if settings.expires_at}
					<Disclosure
						summary={tr('Popraw sumy dzienne z pliku', 'Repair daily totals from a file')}
					>
						<div class="grid justify-items-start gap-3">
							<p class="text-sm text-secondary">
								{tr(
									'Wybierz plik JSON z Health Auto Export, w którym są tylko zakończone dni. Zastąpi te same dni dla zawartych w nim danych, więc sprawdź go najpierw.',
									'Choose a Health Auto Export JSON file that holds only completed days. It replaces the same days for the data in it, so check it first.'
								)}
							</p>
							<label class="field-label w-full" for="{uid}-file"
								><span>{tr('Plik z sumami dziennymi', 'Daily JSON file')}</span>
								<input
									id="{uid}-file"
									class="native-field"
									type="file"
									accept=".json,application/json"
									bind:files
								/>
							</label>
							<Button disabled={busy || !files?.length || !secure} onclick={() => change('repair')}
								>{tr('Popraw sumy', 'Import daily corrections')}</Button
							>
						</div>
					</Disclosure>
				{/if}
			</div>
		</div>
	</Section>
{:else if !error}
	<Skeleton rows={3} />
{/if}
{#if error && !issuing}<div class="mt-4"><FormError message={error} /></div>{/if}

<Modal
	bind:open={issuing}
	title={token
		? tr('Klucz jest gotowy', 'Your key is ready')
		: tr('Klucz dla telefonu', 'Phone key')}
	description={token
		? tr(
				'Wklej go w Health Auto Export jako wartość nagłówka Authorization',
				'Paste it into Health Auto Export as the Authorization header value'
			)
		: tr(
				'Działa 90 dni i pozwala tylko wysyłać wybrane dane',
				'It works for 90 days and only sends the data you choose'
			)}
	{busy}
	error={error || undefined}
	beforeClose={mayClose}
	onclose={() => (token = '')}
>
	{#if token}
		<CopyableLinkField
			autofocus
			label={tr('Klucz', 'Key')}
			hint={tr(
				'Skopiuj teraz, nie pokażemy go ponownie',
				'Copy it now, it will not be shown again'
			)}
			value={'Bearer ' + token}
			copyLabel={tr('Kopiuj klucz', 'Copy the key')}
			oncopied={() => (copied = true)}
		/>
	{:else if settings}
		<form
			id={uid}
			class="grid gap-5"
			onsubmit={(event) => {
				event.preventDefault();
				void change('issue');
			}}
		>
			<CheckList
				label={tr('Co telefon może wysyłać?', 'What may the phone send?')}
				{options}
				bind:value={selected}
				disabled={busy}
			/>
			<Field
				label={tr('Strefa czasowa telefonu', 'Phone time zone')}
				hint={settings.expires_at
					? tr(
							'Aby ją zmienić, najpierw usuń dane z telefonu',
							'To change it, delete the phone data first'
						)
					: undefined}
				required
				maxlength={100}
				bind:value={zone}
				readonly={!!settings.expires_at}
			/>
			{#if settings.active}
				<Callout tone="warning"
					>{tr(
						'Stary klucz przestanie działać od razu. Wpisz nowy w obu automatyzacjach.',
						'The old key stops working at once. Enter the new one in both automations.'
					)}</Callout
				>
			{/if}
		</form>
	{/if}
	{#snippet footer()}
		{#if token}
			<Button tone="signal" onclick={() => (issuing = false)}>{tr('Gotowe', 'Done')}</Button>
		{:else}
			<Button disabled={busy} onclick={() => (issuing = false)}>{tr('Anuluj', 'Cancel')}</Button>
			<Button
				form={uid}
				type="submit"
				tone="signal"
				loading={busy}
				disabled={!selected.length || !secure}>{tr('Utwórz klucz', 'Create phone key')}</Button
			>
		{/if}
	{/snippet}
</Modal>

<ConfirmDialog
	bind:open={asking}
	title={ending === 'token'
		? tr('Odłączyć telefon?', 'Disconnect the phone?')
		: tr('Usunąć dane z telefonu?', 'Delete phone data?')}
	consequence={ending === 'token'
		? tr(
				'Telefon przestanie wysyłać dane, a zapisane dane zostaną. Ponowne połączenie wymaga nowego klucza.',
				'The phone stops sending data and what is saved stays. Connecting it again needs a new key.'
			)
		: tr(
				'Znikną wszystkie dane z Health Auto Export, historia synchronizacji i klucz. Tego nie da się cofnąć.',
				'This deletes all data from Health Auto Export, the sync history and the key. This cannot be undone.'
			)}
	confirmLabel={ending === 'token'
		? tr('Wyłącz klucz', 'Revoke the key')
		: tr('Usuń dane', 'Delete data')}
	tone="stop"
	onconfirm={() => change(ending)}
/>
