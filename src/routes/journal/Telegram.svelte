<script lang="ts">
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
		paired: 'Paired. Each new menu replaces the previous rating or event buttons.',
		conflict:
			'Another consumer or a webhook is active. Disconnect and resolve the conflict before pairing again.'
	};
	type Status = keyof typeof descriptions;
	type Action = 'pair' | 'menu' | 'quick' | 'schedule' | 'hide' | 'disconnect';
	const defaults = {
		morning: '',
		daytime: 0,
		evening: '',
		quiet_start: '22:00',
		quiet_end: '07:00',
		paused: false
	};
	type Connection = {
		status: Status;
		revision?: number;
		timezone?: string;
		shortcut?: boolean;
		schedule?: typeof defaults;
	};
	let current = $state<Connection>();
	let status = $derived(current?.status);
	let settings = $state({ ...defaults });
	let valid = $derived(
		settings.quiet_start !== settings.quiet_end &&
			!!settings.quiet_start &&
			!!settings.quiet_end &&
			(!settings.morning || settings.morning < '11:00') &&
			(!settings.evening || settings.evening >= '18:00')
	);
	let pending = $state<Action | 'refresh'>();
	let sending = $derived(pending === 'pair' || pending === 'menu' || pending === 'quick');
	let generation = 0;
	let notice = $state('');
	let error = $state('');
	$effect(() => {
		current = undefined;
		settings = { ...defaults };
		void update();
	});

	function keepDraft(action: Action | undefined, result: Connection) {
		if (
			current?.status !== 'paired' ||
			current.revision === undefined ||
			result.status !== 'paired'
		)
			return false;
		// Shortcut changes advance the shared revision once without saving a schedule.
		const shortcutChange = action === 'quick' || action === 'hide';
		if (action && action !== 'menu' && !shortcutChange) return false;
		const expectedRevision = current.revision + (shortcutChange ? 1 : 0);
		if (result.revision !== current.revision && result.revision !== expectedRevision) return false;
		const fields = Object.keys(defaults) as (keyof typeof defaults)[];
		return fields.every((key) => current?.schedule?.[key] === result.schedule?.[key]);
	}

	async function update(action?: Action) {
		const account_id = account;
		const request = ++generation;
		pending = action ?? 'refresh';
		notice = '';
		error = '';
		try {
			const result = action
				? await api.post<Connection>(path, {
						account_id,
						action,
						...(action === 'schedule' || action === 'hide' ? { revision: current?.revision } : {}),
						...(action === 'schedule' ? { schedule: { ...settings } } : {})
					})
				: await api.get<Connection>(path);
			if (request !== generation) return;
			if (!keepDraft(action, result)) {
				settings = result.schedule?.quiet_start ? { ...result.schedule } : { ...defaults };
			}
			current = result;
			if (action === 'schedule')
				notice = settings.paused ? 'Automatic prompts paused.' : 'Schedule saved.';
			if (action === 'quick')
				notice =
					'Quick menu sent. Use Otwórz menu again after recording an event or after five minutes.';
			if (action === 'hide') notice = 'Quick shortcut disabled.';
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
				{#if current?.revision !== undefined}
					<Button
						disabled={disabled || !!pending || !!current.schedule?.paused}
						onclick={() => update('quick')}>Send persistent quick menu</Button
					>
					{#if current.shortcut}<Button
							disabled={disabled || !!pending}
							onclick={() => update('hide')}>Disable quick shortcut</Button
						>{/if}
				{/if}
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
	{#if status === 'paired' && current?.revision !== undefined}
		<p class="text-sm text-secondary">
			The persistent shortcut keeps this bot listening for button taps until disabled. Choose a nap,
			meal, hobby or focus event within five minutes. Open Doctorine for details.
		</p>
		<details>
			<summary class="cursor-pointer font-semibold"
				>Optional schedule · {current.timezone} · {current.schedule?.paused
					? 'Paused'
					: current.schedule?.morning || current.schedule?.daytime || current.schedule?.evening
						? 'On'
						: 'Off'}</summary
			>
			<fieldset class="space-y-3 py-3" disabled={disabled || !!pending}>
				<p class="text-sm">
					Leave a time blank to turn that interview off. Rate rest, energy and mood before checking
					device data. Daytime covers sleepiness, interest and focus. Evening covers getting
					started, enjoyment, overload and the day overall.
				</p>
				<div class="flex flex-wrap gap-3">
					<label class="field-label"
						>Morning before 11:00<input
							class="native-field"
							type="time"
							max="10:59"
							bind:value={settings.morning}
						/></label
					>
					<label class="field-label"
						>Daytime interviews<select class="native-field" bind:value={settings.daytime}
							><option value={0}>Off</option><option value={1}>One · 11:00–14:00</option><option
								value={2}>Two · also 14:30–17:30</option
							></select
						></label
					>
					<label class="field-label"
						>Evening from 18:00<input
							class="native-field"
							type="time"
							min="18:00"
							bind:value={settings.evening}
						/></label
					>
				</div>
				<div class="flex flex-wrap gap-3">
					<label class="field-label"
						>Quiet from<input
							class="native-field"
							type="time"
							required
							bind:value={settings.quiet_start}
						/></label
					>
					<label class="field-label"
						>Quiet until<input
							class="native-field"
							type="time"
							required
							bind:value={settings.quiet_end}
						/></label
					>
				</div>
				<label class="flex items-center gap-2"
					><input type="checkbox" bind:checked={settings.paused} />Pause interviews and quick
					shortcut</label
				>
				<p class="text-sm text-secondary">
					Saving cancels current interviews and snoozes. Pausing disables the shortcut until you
					request a new one. Saved quiet hours silence scheduled prompts and the shortcut. You can
					still request a menu here.
				</p>
				{#if !valid}<FormError
						message="Check interview times and choose different quiet hours."
					/>{/if}
				<Button disabled={disabled || !!pending || !valid} onclick={() => update('schedule')}
					>Save schedule</Button
				>
			</fieldset>
		</details>
	{/if}
	{#if notice}<p role="status">{notice}</p>{/if}
	{#if error}<FormError message={error} />{/if}
</div>
