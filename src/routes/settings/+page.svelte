<script lang="ts">
	import {
		Button,
		Link,
		TextInput,
		FormError,
		IconButton,
		PageHeader,
		Section
	} from '@smykla-skalski/sui';
	import { invalidateAll } from '$app/navigation';
	import ReminderSettings from '$lib/ReminderSettings.svelte';
	import WithingsSettings from '$lib/WithingsSettings.svelte';
	import HealthExportSettings from '$lib/HealthExportSettings.svelte';
	import {
		buildCreatePayload,
		createToken,
		expiryLabel,
		lastUsedLabel,
		revokeToken,
		scopeLabel
	} from '$lib/tokens';
	import type { CreatedToken } from '$lib/types';
	import { Copy, KeyRound, Plus } from 'lucide-svelte';
	import type { PageData } from './$types';
	import AccountData from './AccountData.svelte';
	import DeviceSync from './DeviceSync.svelte';
	import HealthProfile from './HealthProfile.svelte';
	import HomeAssistant from './HomeAssistant.svelte';

	let { data }: { data: PageData } = $props();
	let error = $state('');
	let saving = $state(false);
	let revokingId = $state<number | null>(null);
	let created = $state<CreatedToken | null>(null);
	let copied = $state(false);

	const today = new Date().toISOString().slice(0, 10);

	async function submitToken(event: SubmitEvent) {
		event.preventDefault();
		error = '';
		const formEl = event.currentTarget as HTMLFormElement;
		const result = buildCreatePayload(new FormData(formEl));
		if (!result.payload) {
			error = result.error ?? 'Invalid input';
			return;
		}
		saving = true;
		copied = false;
		try {
			created = await createToken(result.payload);
			formEl.reset();
			await invalidateAll();
		} catch (e) {
			error = e instanceof Error ? e.message : 'Create failed';
		} finally {
			saving = false;
		}
	}

	async function revoke(id: number) {
		error = '';
		revokingId = id;
		try {
			await revokeToken(id);
			if (created?.id === id) created = null;
			await invalidateAll();
		} catch (e) {
			error = e instanceof Error ? e.message : 'Revoke failed';
		} finally {
			revokingId = null;
		}
	}

	async function copyToken() {
		if (!created) return;
		try {
			await navigator.clipboard.writeText(created.token);
			copied = true;
		} catch {
			copied = false;
		}
	}
</script>

<section class="space-y-6">
	<PageHeader title="Settings" />
	<Link href="/journal#consent">Journal and source consent settings</Link>
	{#if data.user}
		{#key data.user.id}
			<HealthProfile userId={data.user.id} />
			<DeviceSync account={data.user.id} />
			<Link href="/settings/calendar">Google Calendar preview and sync</Link>
		{/key}
	{/if}
	<Section title="API tokens"
		><div class="space-y-4">
			<p class="text-sm text-secondary">
				Manage long-lived API tokens for service integrations (e.g. the coaching loop). A token
				never expires unless you set a date and stays valid until revoked.
			</p>

			<form
				class="grid gap-4 rounded-md border border-line bg-surface p-4 md:grid-cols-3"
				onsubmit={submitToken}
			>
				<label class="field-label">
					<span>Name</span>
					<TextInput name="name" type="text" maxlength={120} placeholder="coaching loop" required />
				</label>
				<label class="field-label">
					<span class="text-sm font-semibold">Scope</span>
					<select name="scope" class="native-field">
						<option value="full">Full access</option>
						<option value="read">Read-only</option>
					</select>
				</label>
				<label class="field-label">
					<span class="text-sm font-semibold">Expires (optional)</span>
					<input name="expires_at" type="date" class="native-field" min={today} />
				</label>
				<div class="flex items-center gap-3 md:col-span-3">
					<Button type="submit" disabled={saving} tone="signal">
						{#snippet icon()}<Plus size={18} />{/snippet}
						<span>{saving ? 'Creating...' : 'Create token'}</span>
					</Button>
					{#if error}
						<FormError message={error} />
					{/if}
				</div>
			</form>

			{#if created}
				<div class="space-y-2 rounded-md border border-accent bg-accent-tint p-4">
					<p class="text-sm font-semibold text-link">
						Copy your new token now — it will not be shown again.
					</p>
					<div class="flex items-center gap-2">
						<code class="flex-1 overflow-x-auto rounded bg-surface px-3 py-2 text-sm"
							>{created.token}</code
						>
						<Button type="button" onclick={copyToken}>
							{#snippet icon()}<Copy size={18} />{/snippet}
							<span>{copied ? 'Copied' : 'Copy'}</span>
						</Button>
					</div>
				</div>
			{/if}

			<div class="table-cards overflow-hidden rounded-md border border-line bg-surface">
				<table class="data-table">
					<thead>
						<tr>
							<th>Name</th>
							<th>Scope</th>
							<th>Expires</th>
							<th>Last used</th>
							<th class="text-right">Actions</th>
						</tr>
					</thead>
					<tbody>
						{#if data.tokens.length === 0}
							<tr>
								<td colspan="5" class="text-sm text-secondary">
									<span class="inline-flex items-center gap-2"
										><KeyRound size={16} /> No API tokens yet.</span
									>
								</td>
							</tr>
						{:else}
							{#each data.tokens as token}
								<tr>
									<td data-label="Name"><div class="font-semibold">{token.name}</div></td>
									<td data-label="Scope">{scopeLabel(token.scope)}</td>
									<td data-label="Expires">{expiryLabel(token)}</td>
									<td data-label="Last used">{lastUsedLabel(token)}</td>
									<td data-label="Actions" class="text-right">
										<IconButton
											icon="trash"
											type="button"
											label={`Revoke ${token.name}`}
											disabled={revokingId === token.id}
											onclick={() => revoke(token.id)}
										/>
									</td>
								</tr>
							{/each}
						{/if}
					</tbody>
				</table>
			</div>
		</div>
	</Section>
	<ReminderSettings />
	<HomeAssistant />
	<WithingsSettings />
	<HealthExportSettings />
	{#if data.user}<AccountData user={data.user} />{/if}
</section>
