<script lang="ts">
	import {
		Button,
		ConfirmDialog,
		CopyableLinkField,
		EmptyState,
		Field,
		IconButton,
		Modal,
		Section,
		SegmentedControl,
		toast
	} from '@smykla-skalski/sui';
	import { invalidateAll } from '$app/navigation';
	import { page } from '$app/state';
	import { tr } from '$lib/i18n';
	import {
		buildCreatePayload,
		createToken,
		expiryLabel,
		lastUsedLabel,
		revokeToken,
		scopeLabel
	} from '$lib/tokens';
	import type { CreatedToken, PersonalToken } from '$lib/types';
	import FormModal from '$lib/ui/FormModal.svelte';
	import Page from '$lib/ui/Page.svelte';
	import AccountData from '../AccountData.svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
	let adding = $state(page.url.searchParams.has('add'));
	let scope = $state<string | null>('full');
	let created = $state<CreatedToken | null>(null);
	let copied = $state(false);
	let removing = $state<PersonalToken>();
	let asking = $state(false);

	const today = new Date().toISOString().slice(0, 10);

	async function create(form: FormData) {
		const { payload, error: problem } = buildCreatePayload(form);
		if (!payload)
			throw new Error(problem ?? tr('Sprawdź pola formularza', 'Check the form fields'));
		copied = false;
		created = await createToken(payload);
		await invalidateAll();
	}

	async function revoke() {
		if (!removing) return;
		await revokeToken(removing.id);
		await invalidateAll();
		toast({ title: tr('Klucz usunięty', 'Key revoked') });
	}

	function mayClose() {
		return (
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

{#snippet open()}
	<Button
		tone="signal"
		onclick={() => {
			scope = 'full';
			adding = true;
		}}>{tr('Utwórz klucz', 'Create key')}</Button
	>
{/snippet}

<Page title={tr('Konto i dostęp', 'Account and access')} actions={open}>
	<Section
		class="max-w-3xl"
		title={tr('Klucze dostępu', 'Access keys')}
		count={data.tokens.length || undefined}
		description={tr(
			'Dla programów, które korzystają z Twoich danych przez API',
			'For programs that use your data through the API'
		)}
	>
		{#if data.tokens.length}
			<ul role="list" class="keys">
				{#each data.tokens as token (token.id)}
					<li>
						<div class="min-w-0">
							<strong>{token.name}</strong>
							<p class="text-sm text-secondary">
								{scopeLabel(token.scope)}. {expiryLabel(token)}. {lastUsedLabel(token)}
							</p>
						</div>
						<IconButton
							icon="trash"
							label={`${tr('Usuń klucz', 'Revoke')} ${token.name}`}
							onclick={() => {
								removing = token;
								asking = true;
							}}
						/>
					</li>
				{/each}
			</ul>
		{:else}
			<EmptyState
				title={tr('Nie ma jeszcze kluczy', 'No access keys yet')}
				description={tr(
					'Klucz pozwala innemu programowi odczytać dane z Doctorine',
					'A key lets another program read data from Doctorine'
				)}
				action={open}
			/>
		{/if}
	</Section>

	{#if data.user}<AccountData user={data.user} />{/if}
</Page>

<FormModal
	bind:open={adding}
	title={tr('Nowy klucz dostępu', 'New access key')}
	submitLabel={tr('Utwórz klucz', 'Create key')}
	save={create}
>
	<Field
		label={tr('Nazwa', 'Name')}
		hint={tr('Na przykład program, który go użyje', 'For example, the program that will use it')}
		name="name"
		maxlength={120}
		autocomplete="off"
		required
	/>
	<SegmentedControl
		label={tr('Dostęp', 'Access')}
		name="scope"
		bind:value={scope}
		options={[
			{ value: 'full', label: tr('Pełny', 'Full access') },
			{ value: 'read', label: tr('Tylko odczyt', 'Read-only') }
		]}
	/>
	<label class="field-label"
		><span>{tr('Ważny do (opcjonalnie)', 'Expires (optional)')}</span>
		<input name="expires_at" type="date" class="native-field" min={today} />
	</label>
	<p class="text-sm text-secondary">
		{tr(
			'Bez daty klucz działa, dopóki go nie usuniesz.',
			'Without a date the key works until you revoke it.'
		)}
	</p>
</FormModal>

<Modal
	open={!!created}
	title={tr('Klucz jest gotowy', 'Your key is ready')}
	description={tr(
		'Skopiuj go teraz, nie pokażemy go ponownie',
		'Copy it now, it will not be shown again'
	)}
	beforeClose={mayClose}
	onclose={() => (created = null)}
>
	{#if created}
		<CopyableLinkField
			autofocus
			label={created.name}
			value={created.token}
			copyLabel={tr('Kopiuj klucz', 'Copy the key')}
			oncopied={() => (copied = true)}
		/>
	{/if}
	{#snippet footer()}
		<Button tone="signal" onclick={() => (created = null)}>{tr('Gotowe', 'Done')}</Button>
	{/snippet}
</Modal>

<ConfirmDialog
	bind:open={asking}
	title={removing
		? `${tr('Usunąć klucz', 'Revoke the key')} ${removing.name}?`
		: tr('Usunąć klucz?', 'Revoke the key?')}
	consequence={tr(
		'Program, który go używa, od razu straci dostęp. Tego nie da się cofnąć.',
		'The program that uses it loses access at once. This cannot be undone.'
	)}
	confirmLabel={tr('Usuń klucz', 'Revoke key')}
	failedLabel={(reason) =>
		reason instanceof Error
			? reason.message
			: tr('Nie udało się usunąć klucza', 'The key could not be revoked')}
	tone="stop"
	onconfirm={revoke}
/>

<style>
	.keys li {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--sui-space-4);
		padding-block: var(--sui-space-3);
	}
	.keys li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
</style>
