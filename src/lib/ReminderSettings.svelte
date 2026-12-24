<script lang="ts">
	import { Button, Checkbox, Field, FormError, Section, toast } from '@smykla-skalski/sui';
	import { onMount } from 'svelte';
	import { api } from '$lib/apiClient';
	import { formatDate } from '$lib/format';
	import { tr } from '$lib/i18n';
	import FormModal from '$lib/ui/FormModal.svelte';
	import { zoneName } from '$lib/recent';

	type Settings = {
		available: boolean;
		enabled: boolean;
		registered: boolean;
		timezone: string;
		mute_dates: boolean;
		mute_recap: boolean;
		snooze_until: string;
	};

	const path = '/api/reminders';
	let settings = $state<Settings>();
	let busy = $state(false);
	let editing = $state(false);
	let error = $state('');

	const editable = $derived(settings?.available && (!settings.registered || settings.enabled));
	const standing = $derived.by(() => {
		if (!settings?.registered) return tr('Wyłączone', 'Off');
		if (!editable)
			return tr(
				'Wstrzymane. Wyłącz je, zanim wybierzesz inny czat.',
				'Paused. Disable them before you choose another chat.'
			);
		return [
			`${tr('Włączone', 'On')}, ${zoneName(settings.timezone)}`,
			settings.snooze_until &&
				`${tr('wstrzymane do', 'paused until')} ${formatDate(settings.snooze_until)}`,
			settings.mute_dates && tr('bez terminów badań', 'without due dates'),
			settings.mute_recap && tr('bez niedzielnego podsumowania', 'without the Sunday recap')
		]
			.filter(Boolean)
			.join(', ');
	});

	const unconfirmed = () =>
		tr(
			'Nie udało się potwierdzić zmiany. Odśwież stronę i sprawdź ustawienia.',
			'Cannot confirm the change. Reload to check your settings.'
		);

	async function refresh() {
		settings = await api.get<Settings>(path);
	}

	onMount(() => {
		refresh().catch(
			() => (error = tr('Nie udało się wczytać przypomnień.', 'Cannot load reminder settings.'))
		);
	});

	async function save(form: FormData) {
		error = '';
		try {
			await api.post(path, {
				chat_id: form.get('chat_id') ?? '',
				snooze_until: form.get('snooze_until'),
				mute_dates: form.has('mute_dates'),
				mute_recap: form.has('mute_recap')
			});
			await refresh();
		} catch {
			throw new Error(unconfirmed());
		}
		toast({ title: tr('Przypomnienia zapisane', 'Reminder settings saved') });
	}

	async function disable() {
		busy = true;
		error = '';
		try {
			await api.del(path);
			await refresh();
			toast({ title: tr('Przypomnienia wyłączone', 'Reminders disabled') });
		} catch {
			error = unconfirmed();
		} finally {
			busy = false;
		}
	}
</script>

{#if settings?.available || settings?.registered || error}
	<Section
		title={tr('Przypomnienia w Telegramie', 'Telegram reminders')}
		description={tr(
			'Jedna wiadomość dziennie między 9:00 a 21:00, bez nazw badań i wyników',
			'One message a day between 09:00 and 21:00, without test names or results'
		)}
	>
		{#if settings}
			<p>{standing}</p>
			<div class="mt-3 flex flex-wrap gap-2">
				{#if editable}
					<Button disabled={busy} onclick={() => (editing = true)}
						>{settings.enabled
							? tr('Zmień przypomnienia', 'Change reminders')
							: tr('Włącz przypomnienia', 'Turn on reminders')}</Button
					>
				{/if}
				{#if settings.registered}
					<Button disabled={busy} onclick={disable}
						>{tr('Wyłącz przypomnienia', 'Disable reminders')}</Button
					>
				{/if}
			</div>
		{/if}
		{#if error}<div class="mt-3"><FormError message={error} /></div>{/if}
	</Section>

	<FormModal
		bind:open={editing}
		title={tr('Przypomnienia w Telegramie', 'Telegram reminders')}
		submitLabel={settings?.enabled
			? tr('Zapisz przypomnienia', 'Save reminders')
			: tr('Sprawdź i włącz', 'Verify and enable reminders')}
		{save}
	>
		{#if !settings?.enabled}
			<Field
				label={tr('Numer prywatnego czatu', 'Your verified private chat ID')}
				hint={tr(
					'Ten sam numer, który jest wpisany na serwerze. Nie pokażemy go ponownie.',
					'The same number the server holds. It will not be shown again.'
				)}
				type="password"
				inputmode="numeric"
				pattern="[1-9][0-9]*"
				name="chat_id"
				autocomplete="off"
				required
			/>
		{/if}
		<label class="field-label">
			<span>{tr('Wstrzymaj do (opcjonalnie)', 'Snooze until (optional)')}</span>
			<input type="date" class="native-field" name="snooze_until" value={settings?.snooze_until} />
		</label>
		<div class="grid gap-1">
			<Checkbox
				class="-ms-2"
				name="mute_dates"
				checked={settings?.mute_dates}
				label={tr('Nie przypominaj o terminach badań', 'Mute due dates')}
				description={tr(
					'Dotyczy też wiadomości tydzień przed terminem i tydzień po nim',
					'Also mutes the messages one week before and after'
				)}
			/>
			<Checkbox
				class="-ms-2"
				name="mute_recap"
				checked={settings?.mute_recap}
				label={tr('Nie wysyłaj niedzielnego podsumowania', 'Mute Sunday recap')}
			/>
		</div>
	</FormModal>
{/if}
