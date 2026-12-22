<script lang="ts">
	import { Button, Field, FormError, Plate } from '@smykla-skalski/sui';
	import { onMount } from 'svelte';
	import { api } from '$lib/apiClient';

	type Connection = {
		timezone: string;
		metrics: string[] | null;
		expires_at: string | null;
		last_sync: string | null;
		active: boolean;
	};
	const base = '/api/health-export';
	const options = [
		['step_count', 'Step Count'],
		['active_energy', 'Active Energy'],
		['apple_exercise_time', 'Apple Exercise Time'],
		['sleep_analysis', 'Sleep Analysis'],
		['weight_body_mass', 'Weight & Body Mass'],
		['blood_pressure', 'Blood Pressure']
	];
	let settings = $state<Connection>();
	let zone = $state('');
	let selected = $state<string[]>([]);
	let origin = $state('');
	let token = $state('');
	let busy = $state(false);
	let message = $state('');
	let error = $state('');
	let deleting = $state(false);
	let files = $state<FileList>();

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
		refresh().catch(() => (error = 'Cannot load Health Auto Export settings.'));
	});

	async function change(action: 'issue' | 'token' | 'settings' | 'repair') {
		busy = true;
		token = message = error = '';
		deleting = false;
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
					error = 'Choose a daily JSON file up to 256 KiB.';
					return;
				}
				const result = await fetch(base + '/repair', {
					method: 'POST',
					headers: { 'content-type': 'application/json' },
					body: file
				});
				if (!result.ok) {
					error = 'Repair rejected. Check selected metrics, timezone and daily summary format.';
					return;
				}
				files = undefined;
				message = 'Daily summaries imported.';
			} else {
				await api.del(base + '/' + action);
				await refresh();
				message =
					action === 'token'
						? 'Phone token revoked. Imported data retained.'
						: 'Health Auto Export data deleted.';
			}
		} catch {
			error = 'Cannot confirm the change. Reload to check your settings.';
		} finally {
			busy = false;
		}
	}
</script>

<Plate title="Health Auto Export" aria-label="Health Auto Export"
	><div class="space-y-4">
		{#if settings}
			{#if !origin.startsWith('https://')}
				<p role="alert">Open Doctorine over HTTPS to create a token or send health data.</p>
			{/if}
			<p class="text-sm text-secondary">
				Connect Apple Health using a write-only token. Choose only the metrics you want to send.
			</p>
			{#if settings.expires_at}
				<p class="text-sm">
					{settings.active
						? 'Token expires ' + new Date(settings.expires_at).toLocaleString()
						: 'Token expired or revoked'} · Last phone sync {settings.last_sync
						? new Date(settings.last_sync).toLocaleString()
						: 'never'}
				</p>
			{/if}
			<form
				class="space-y-3"
				onsubmit={(e) => {
					e.preventDefault();
					change('issue');
				}}
			>
				<fieldset class="grid gap-2 sm:grid-cols-2" disabled={busy}>
					<legend class="mb-2 text-sm font-semibold">Allowed metrics</legend>
					{#each options as [key, label] (key)}
						<label class="flex items-center gap-2 text-sm"
							><input
								class="group-check"
								type="checkbox"
								value={key}
								bind:group={selected}
							/>{label}</label
						>
					{/each}
				</fieldset>
				<Field
					label="IANA timezone"
					required
					maxlength={100}
					bind:value={zone}
					readonly={!!settings.expires_at}
				/>
				<Button
					disabled={busy || !selected.length || !origin.startsWith('https://')}
					type="submit"
					tone="signal"
				>
					{settings.active ? 'Replace phone token' : 'Create phone token'} (90 days)
				</Button>
				{#if settings.active}
					<p class="text-sm">
						Replacing the token stops the old one immediately. Update both automations after any
						change.
					</p>
				{/if}
			</form>
			{#if token}
				<div class="space-y-2 rounded-md bg-inset p-3">
					<Field
						label="Authorization header · copy now, shown once"
						readonly
						value={'Bearer ' + token}
						onfocus={(e) => e.currentTarget.select()}
					/>
					<Button onclick={() => (token = '')}>Hide token</Button>
				</div>
			{/if}
			<details class="space-y-2 text-sm" open={!!token}>
				<summary class="cursor-pointer font-semibold">Set up and retry phone sync</summary>
				<p>
					Use Health Auto Export → REST API → Health Metrics → JSON v2. Use HTTPS and set
					Authorization to the copied value. Send only enabled metrics. Set Date Range to Yesterday.
				</p>
				<p>Steps, energy, exercise and sleep · Summarize Data on, group by day.</p>
				<code class="break-all">{origin}{base}/daily</code>
				<p>Weight and blood pressure · Summarize Data off, use a separate automation.</p>
				<code class="break-all">{origin}{base}/individual</code>
				<p>
					iOS can delay background runs. Unlock your iPhone and run the automation manually for
					missed dates. Repeated readings are safe to send.
				</p>
			</details>
			{#if settings.expires_at}
				<details class="space-y-2 text-sm">
					<summary class="cursor-pointer font-semibold">Repair daily totals</summary>
					<p>
						Choose a Health Auto Export JSON file containing only completed daily summaries. This
						replaces matching days for the included metrics. Check the file before importing.
					</p>
					<input
						class="native-field"
						aria-label="Daily JSON file"
						type="file"
						accept=".json,application/json"
						bind:files
					/>
					<Button
						disabled={busy || !files?.length || !origin.startsWith('https://')}
						onclick={() => change('repair')}>Import daily corrections</Button
					>
				</details>
				<div class="flex flex-wrap gap-2">
					{#if settings.active}
						<Button disabled={busy} onclick={() => change('token')}>Revoke phone token</Button>
					{/if}
					{#if deleting}
						<p>Delete all phone imports, sync history and the token? This cannot be undone.</p>
						<Button disabled={busy} onclick={() => change('settings')} tone="stop-quiet"
							>Confirm deletion</Button
						>
						<Button onclick={() => (deleting = false)}>Cancel</Button>
					{:else}
						<Button disabled={busy} onclick={() => (deleting = true)} tone="stop-quiet"
							>Delete phone source</Button
						>
					{/if}
				</div>
			{/if}
		{/if}
		{#if error}<FormError message={error} />{/if}
		{#if message}<p role="status" class="text-sm">{message}</p>{/if}
	</div></Plate
>
