<script lang="ts">
	import { Button, TextInput, Checkbox, Plate } from '@smykla-skalski/sui';
	import { onMount } from 'svelte';
	import { api } from '$lib/apiClient';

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
	let error = $state('');
	let notice = $state('');

	async function refresh() {
		settings = await api.get<Settings>(path);
	}

	onMount(() => {
		refresh().catch(() => (error = 'Cannot load reminder settings.'));
	});

	async function update(form?: FormData) {
		busy = true;
		error = notice = '';
		try {
			if (form) {
				await api.post(path, {
					chat_id: form.get('chat_id') ?? '',
					snooze_until: form.get('snooze_until'),
					mute_dates: form.has('mute_dates'),
					mute_recap: form.has('mute_recap')
				});
			} else {
				await api.del(path);
			}
			await refresh();
			notice = form ? 'Reminder settings saved.' : 'Reminders disabled.';
		} catch {
			error = 'Cannot confirm the change. Reload to check your settings.';
		} finally {
			busy = false;
		}
	}
</script>

{#if settings?.available || settings?.registered || error || notice}
	<Plate title="Private Telegram reminders" aria-label="Telegram reminders"
		><div class="space-y-3">
			{#if settings?.available && (!settings.registered || settings.enabled)}
				<p class="text-sm text-secondary">
					One daily count and a sign-in link between 09:00 and 21:00 ({settings.timezone}). No test
					names or results.
				</p>
				<form
					class="grid gap-3"
					onsubmit={(e) => {
						e.preventDefault();
						update(new FormData(e.currentTarget));
					}}
				>
					{#if !settings.enabled}
						<label class="field-label">
							<span>Confirm your verified private chat ID</span>
							<TextInput
								type="password"
								inputmode="numeric"
								pattern="[1-9][0-9]*"
								name="chat_id"
								autocomplete="off"
								required
							/>
						</label>
					{/if}
					<label class="field-label">
						<span>Snooze until (optional)</span>
						<input
							type="date"
							class="native-field"
							name="snooze_until"
							value={settings.snooze_until}
						/>
					</label>
					<Checkbox name="mute_dates" checked={settings.mute_dates}>
						Mute due dates and reminders one week before and after</Checkbox
					>
					<Checkbox name="mute_recap" checked={settings.mute_recap}>Mute Sunday recap</Checkbox>
					<Button type="submit" disabled={busy} tone="signal">
						{settings.enabled ? 'Save reminders' : 'Verify and enable reminders'}
					</Button>
				</form>
			{:else if settings?.registered}
				<p>Delivery is paused. Disable reminders before registering a different destination.</p>
			{/if}
			{#if settings?.registered}
				<Button type="button" disabled={busy} onclick={() => update()}>Disable reminders</Button>
			{/if}
			<p class={error ? 'text-danger' : ''} role="status">{error || notice}</p>
		</div></Plate
	>
{/if}
