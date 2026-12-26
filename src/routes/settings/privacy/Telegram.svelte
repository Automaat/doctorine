<script lang="ts">
	import {
		Button,
		Checkbox,
		Disclosure,
		FormError,
		Section,
		SettingList,
		SettingRow,
		toast
	} from '@smykla-skalski/sui';
	import { api, ApiError } from '$lib/apiClient';
	import { tr } from '$lib/i18n';
	import { zoneName } from '$lib/recent';

	const uid = $props.id();

	let {
		account,
		disabled,
		refresh
	}: { account: number; disabled: boolean; refresh: () => Promise<void> } = $props();
	const path = '/api/journal/telegram';
	type Status = 'unavailable' | 'disconnected' | 'pending' | 'paired' | 'conflict';
	const descriptions = (): Record<Status, string> => ({
		unavailable: tr(
			'Bot nie jest ustawiony na serwerze dla tego konta.',
			'The bot is not set up on the server for this account.'
		),
		disconnected: tr(
			'Niepołączony. Bot wyśle Ci przycisk do potwierdzenia.',
			'Not connected. The bot will send you a button to confirm.'
		),
		pending: tr(
			'Naciśnij Połącz w prywatnym czacie w ciągu 5 minut, a potem odśwież połączenie.',
			'Tap Połącz in your private chat within 5 minutes, then refresh the connection.'
		),
		paired: tr('Połączony.', 'Connected.'),
		conflict: tr(
			'Innego programu używa ten sam bot. Odłącz Telegram, wyłącz tamten program i połącz ponownie.',
			'Another program uses the same bot. Disconnect Telegram, stop that program and connect again.'
		)
	});
	type Action = 'pair' | 'menu' | 'quick' | 'schedule' | 'hide' | 'disconnect';
	const defaults = {
		morning: '',
		after_wake: undefined as boolean | undefined,
		daytime: 0,
		evening: '',
		quiet_start: '22:00',
		quiet_end: '07:00',
		paused: false
	};
	type DaytimeWindow = { start: string; end: string };
	type Connection = {
		status: Status;
		revision?: number;
		timezone?: string;
		shortcut?: boolean;
		evening_link?: boolean;
		schedule?: typeof defaults & { daytime_window?: DaytimeWindow };
	};
	let current = $state<Connection>();
	let status = $derived(current?.status);
	let settings = $state({ ...defaults });
	let custom = $state(false);
	let range = $state<DaytimeWindow>({ start: '', end: '' });
	let customEnabled = $derived(settings.daytime === 1 && custom);
	let windowValid = $derived(
		!customEnabled ||
			(/^1[1-7]:[0-5]\d$/.test(range.start) &&
				/^1[1-7]:[0-5]\d$|^18:00$/.test(range.end) &&
				range.start < range.end)
	);
	let valid = $derived(
		windowValid &&
			settings.quiet_start !== settings.quiet_end &&
			!!settings.quiet_start &&
			!!settings.quiet_end &&
			(!settings.morning || settings.morning < '11:00') &&
			(!settings.evening || settings.evening >= '18:00')
	);
	let pending = $state<Action | 'refresh'>();
	let sending = $derived(pending === 'pair' || pending === 'menu' || pending === 'quick');
	let generation = 0;
	let error = $state('');
	$effect(() => {
		current = undefined;
		loadSchedule();
		void update();
	});

	function loadSchedule(schedule?: Connection['schedule']) {
		settings = schedule?.quiet_start ? { ...schedule } : { ...defaults };
		custom = !!schedule?.daytime_window;
		range = schedule?.daytime_window ? { ...schedule.daytime_window } : { start: '', end: '' };
	}

	function scheduleToSave() {
		if (customEnabled) return { ...settings, daytime_window: { ...range } };
		if (current?.schedule?.daytime_window) return { ...settings, daytime_window: null };
		return { ...settings };
	}

	/**
	 * Keeps unsaved edits while the stored schedule is the same. Turning the quick menu on or off
	 * advances the shared revision once without saving a schedule.
	 */
	function keepDraft(action: Action | undefined, result: Connection) {
		if (
			current?.status !== 'paired' ||
			current.revision === undefined ||
			result.status !== 'paired'
		)
			return false;
		const shortcutChange = action === 'quick' || action === 'hide';
		if (action && action !== 'menu' && !shortcutChange) return false;
		const expectedRevision = current.revision + (shortcutChange ? 1 : 0);
		if (result.revision !== current.revision && result.revision !== expectedRevision) return false;
		const fields = Object.keys(defaults) as (keyof typeof defaults)[];
		const before = current.schedule?.daytime_window;
		const after = result.schedule?.daytime_window;
		return (
			before?.start === after?.start &&
			before?.end === after?.end &&
			fields.every((key) => current?.schedule?.[key] === result.schedule?.[key])
		);
	}

	const standing = $derived.by(() => {
		const schedule = current?.schedule;
		if (schedule?.paused) return tr('wstrzymane', 'paused');
		return schedule?.morning || schedule?.daytime || schedule?.evening
			? tr('włączone', 'on')
			: tr('wyłączone', 'off');
	});

	const done: Partial<Record<Action, () => { title: string; description?: string }>> = {
		schedule: () => ({
			title: settings.paused
				? tr('Pytania wstrzymane', 'Questions paused')
				: tr('Godziny zapisane', 'Schedule saved')
		}),
		quick: () => ({
			title: tr('Stałe menu wysłane', 'Quick menu sent'),
			description: tr(
				'Naciśnij Otwórz menu, gdy chcesz coś zapisać',
				'Tap Otwórz menu whenever you want to record something'
			)
		}),
		hide: () => ({ title: tr('Stałe menu wyłączone', 'Quick menu turned off') }),
		menu: () => ({
			title: tr('Pytanie wysłane', 'Question sent'),
			description: tr(
				'Ocenę cofniesz w ciągu 5 minut przyciskiem Cofnij ocenę',
				'You can undo the rating within 5 minutes with Cofnij ocenę'
			)
		})
	};

	async function update(action?: Action) {
		const account_id = account;
		const request = ++generation;
		pending = action ?? 'refresh';
		error = '';
		try {
			const result = action
				? await api.post<Connection>(path, {
						account_id,
						action,
						...(action === 'schedule' || action === 'hide' ? { revision: current?.revision } : {}),
						...(action === 'schedule' ? { schedule: scheduleToSave() } : {})
					})
				: await api.get<Connection>(path);
			if (request !== generation) return;
			if (!keepDraft(action, result)) {
				loadSchedule(result.schedule);
			}
			current = result;
			if (action && action in done) toast(done[action]!());
		} catch (e) {
			if (request !== generation) return;
			error =
				e instanceof ApiError && e.status === 429
					? tr('Odczekaj chwilę przed kolejną próbą.', 'Please wait before retrying.')
					: tr(
							'Nie udało się potwierdzić zmiany w Telegramie. Odśwież połączenie, aby je sprawdzić.',
							'Telegram action unconfirmed. Refresh to check the connection.'
						);
		} finally {
			if (request === generation) pending = undefined;
		}
	}
</script>

<Section
	level={3}
	title={tr('Połączenie z Telegramem', 'Telegram connection')}
	description={tr(
		'Telegram widzi tylko naciśnięte przyciski. Nie odpisuj tekstem',
		'Telegram sees only the buttons you tap. Never reply with text'
	)}
>
	{#if status}<p role="status">{descriptions()[status]}</p>{/if}

	{#if status === 'paired'}
		<SettingList class="mt-2">
			<SettingRow
				unsavedLabel=""
				name={tr('Pytanie o energię', 'Energy question')}
				why={tr(
					'Jednorazowe, przyciski działają 5 minut',
					'Asked once, its buttons work for 5 minutes'
				)}
			>
				{#snippet control()}
					<Button disabled={disabled || !!pending} onclick={() => update('menu')}
						>{tr('Wyślij pytanie', 'Send energy question')}</Button
					>
				{/snippet}
			</SettingRow>
			{#if current?.revision !== undefined}
				<SettingRow
					unsavedLabel=""
					name={tr('Stałe menu', 'Quick menu')}
					why={tr(
						'Zapisuje drzemkę, posiłek, hobby lub skupienie. Bot czeka na naciśnięcia, dopóki go nie wyłączysz',
						'Records a nap, meal, hobby or focus. The bot waits for taps until you turn it off'
					)}
				>
					{#snippet control()}
						<div class="flex flex-wrap gap-2">
							<Button
								disabled={disabled || !!pending || !!current?.schedule?.paused}
								onclick={() => update('quick')}>{tr('Wyślij menu', 'Send quick menu')}</Button
							>
							{#if current?.shortcut}<Button
									tone="ghost"
									disabled={disabled || !!pending}
									onclick={() => update('hide')}>{tr('Wyłącz menu', 'Turn off quick menu')}</Button
								>{/if}
						</div>
					{/snippet}
				</SettingRow>
			{/if}
		</SettingList>

		{#if current?.revision !== undefined}
			<Disclosure
				class="mt-3"
				summary={tr('Pytania o stałych porach', 'Scheduled questions')}
				hint={[standing, current.timezone && zoneName(current.timezone)].filter(Boolean).join(', ')}
			>
				<fieldset class="grid gap-5" disabled={disabled || !!pending}>
					<p class="text-sm text-secondary">
						{tr(
							'Na odpowiedź w Telegramie masz 30 minut od wysłania. Puste pole wyłącza pytanie. Rano oceń się, zanim spojrzysz na dane z zegarka.',
							'You have 30 minutes from delivery to answer in Telegram. An empty field turns a question off. In the morning, rate yourself before you look at device data.'
						)}
					</p>
					<div class="grid items-start gap-4 sm:grid-cols-3">
						<div class="field">
							<label class="field-label"
								><span>{tr('Rano, przed 11:00', 'Morning, before 11:00')}</span><input
									class="native-field"
									type="time"
									max="10:59"
									aria-describedby="{uid}-morning"
									bind:value={settings.morning}
								/></label
							>
							<p id="{uid}-morning" class="text-sm text-secondary">
								{tr(
									'Wyspanie, energia, nastrój, wstawanie, senność i chęć rozpoczęcia dnia',
									'Rest, energy, mood, getting up, sleepiness and drive to start the day'
								)}
							</p>
						</div>
						<div class="field">
							<label class="field-label"
								><span>{tr('W ciągu dnia', 'Daytime')}</span><select
									class="native-field"
									aria-describedby="{uid}-daytime"
									bind:value={settings.daytime}
									><option value={0}>{tr('Bez pytań', 'Off')}</option><option value={1}
										>{tr('Raz', 'Once')}</option
									><option value={2}
										>{tr(
											'Dwa razy, 11:00–14:00 i 14:30–17:30',
											'Twice, 11:00–14:00 and 14:30–17:30'
										)}</option
									></select
								></label
							>
							<p id="{uid}-daytime" class="text-sm text-secondary">
								{tr('Senność, zainteresowanie, skupienie', 'Sleepiness, interest, focus')}
							</p>
						</div>
						<div class="field">
							<label class="field-label"
								><span>{tr('Wieczorem, od 18:00', 'Evening, from 18:00')}</span><input
									class="native-field"
									type="time"
									min="18:00"
									aria-describedby="{uid}-evening"
									bind:value={settings.evening}
								/></label
							>
							<p id="{uid}-evening" class="text-sm text-secondary">
								{current?.evening_link
									? tr(
											'Przycisk „Podsumuj dzień” otwiera dziennik w Doctorine. Możesz wrócić później.',
											'A single button opens the evening summary in Doctorine. You can return later.'
										)
									: tr(
											'Trudność z rozpoczęciem, przyjemność, przeciążenie, cały dzień',
											'Difficulty starting, enjoyment, overload, the whole day'
										)}
							</p>
						</div>
					</div>
					{#if settings.daytime === 1}
						<Checkbox
							class="-ms-2"
							bind:checked={custom}
							label={tr(
								'Własne godziny zamiast 11:00–14:00',
								'Your own hours instead of 11:00–14:00'
							)}
							description={tr(
								'Pytanie przychodzi o losowej minucie w tym oknie, poza ciszą nocną',
								'The question comes at a random minute within these hours, outside quiet hours'
							)}
						/>
						{#if custom}
							<div class="grid gap-4 sm:grid-cols-3">
								<label class="field-label"
									><span>{tr('Najwcześniej o', 'Not before')}</span><input
										class="native-field"
										type="time"
										required
										min="11:00"
										max="17:59"
										step="60"
										bind:value={range.start}
									/></label
								>
								<label class="field-label"
									><span>{tr('Przed', 'Before')}</span><input
										class="native-field"
										type="time"
										required
										min="11:01"
										max="18:00"
										step="60"
										bind:value={range.end}
									/></label
								>
							</div>
						{/if}
					{:else if current.schedule?.daytime_window}
						<p class="text-sm text-secondary">
							{tr(
								'Zapis usunie Twoje własne godziny w ciągu dnia.',
								'Saving removes your own daytime hours.'
							)}
						</p>
					{/if}
					<div class="grid gap-4 sm:grid-cols-3">
						<label class="field-label"
							><span>{tr('Cisza od', 'Quiet from')}</span><input
								class="native-field"
								type="time"
								required
								bind:value={settings.quiet_start}
							/></label
						>
						<label class="field-label"
							><span>{tr('Cisza do', 'Quiet until')}</span><input
								class="native-field"
								type="time"
								required
								bind:value={settings.quiet_end}
							/></label
						>
					</div>
					{#if settings.morning}
						<Checkbox
							class="-ms-2"
							checked={settings.after_wake ?? false}
							onchange={(event) => (settings.after_wake = event.currentTarget.checked)}
							label={tr('Zapytaj wcześniej po przebudzeniu', 'Ask earlier after waking')}
							description={tr(
								'Jeśli Garmin zdąży przesłać koniec snu, ankieta przyjdzie 10–15 minut po pobudce, poza godzinami ciszy. Wymaga zgody na kontekst z Garmina. W pozostałych przypadkach obowiązuje ustawiona godzina.',
								'If Garmin reports the end of sleep in time, the survey arrives 10–15 minutes after waking, outside quiet hours. Requires Garmin context consent. Otherwise the scheduled time applies.'
							)}
						/>
					{/if}
					<Checkbox
						class="-ms-2"
						bind:checked={settings.paused}
						label={tr('Wstrzymaj pytania i stałe menu', 'Pause questions and the quick menu')}
						description={tr(
							'Po wznowieniu wyślij stałe menu jeszcze raz',
							'After you resume, send the quick menu again'
						)}
					/>
					{#if !windowValid}<FormError
							message={tr(
								'Wybierz początek i późniejszy koniec między 11:00 a 18:00.',
								'Choose a start and a later end between 11:00 and 18:00.'
							)}
						/>{:else if !valid}<FormError
							message={tr(
								'Sprawdź godziny pytań i wybierz różne godziny ciszy.',
								'Check the question times and choose different quiet hours.'
							)}
						/>{/if}
					<div>
						<Button disabled={disabled || !!pending || !valid} onclick={() => update('schedule')}
							>{tr('Zapisz godziny', 'Save schedule')}</Button
						>
					</div>
					<Disclosure inline summary={tr('Co się dzieje po zapisie', 'What saving changes')}>
						<p class="text-sm text-secondary">
							{tr(
								'Zapis anuluje pytania, które właśnie czekają na odpowiedź. Dzisiejsza pora w ciągu dnia losuje się od nowa tylko wtedy, gdy pytanie jeszcze nie wyszło. Pominięte pytania nie wracają. W czasie ciszy bot milczy, ale możesz wysłać menu stąd.',
								'Saving cancels questions that are waiting for an answer. Today’s daytime minute is drawn again only if no question went out yet. Missed questions do not come back. The bot stays silent in quiet hours, but you can still send a menu from here.'
							)}
						</p>
					</Disclosure>
				</fieldset>
			</Disclosure>
		{/if}
	{/if}

	{#if status !== 'unavailable'}
		<div class="mt-4 flex flex-wrap gap-2">
			{#if status === 'disconnected'}
				<Button tone="signal" disabled={disabled || !!pending} onclick={() => update('pair')}
					>{tr('Połącz Telegram', 'Connect Telegram')}</Button
				>
			{/if}
			<Button
				disabled={disabled || !!pending}
				onclick={async () => {
					await update();
					await refresh();
				}}>{tr('Odśwież połączenie', 'Refresh connection')}</Button
			>
			{#if sending || (status && status !== 'disconnected')}
				<Button
					tone="stop-quiet"
					disabled={!sending && (disabled || !!pending)}
					onclick={() => update('disconnect')}
					>{tr('Odłącz Telegram', 'Disconnect Telegram')}</Button
				>
			{/if}
		</div>
	{/if}
	{#if error}<div class="mt-3"><FormError message={error} /></div>{/if}
</Section>

<style>
	.field {
		display: grid;
		gap: var(--sui-row-copy-gap);
	}
</style>
