<script lang="ts">
	import { Button, Card, Field, Modal, Section } from '@smykla-skalski/sui';
	import { tr } from '$lib/i18n';

	const uid = $props.id();

	let { user }: { user: { id: number; username: string } } = $props();
	let leaving = $state(false);
	let confirmation = $state('');
	let message = $state('');
	let pending = $state(false);
	const phrase = $derived('DELETE ' + user.username);

	async function erase(event: SubmitEvent) {
		event.preventDefault();
		if (pending || confirmation !== phrase) return;
		pending = true;
		message = '';
		try {
			const response = await fetch('/api/account', {
				method: 'DELETE',
				headers: { 'content-type': 'application/json' },
				body: JSON.stringify({ id: user.id, confirm: confirmation })
			});
			if (response.status === 204 || response.status === 202) {
				if (response.status === 202)
					window.alert(
						tr(
							'Konto usunięte. Pliki jeszcze się usuwają. Napisz do osoby, która prowadzi serwer.',
							'Account removed. File cleanup is pending. Contact whoever runs the server.'
						)
					);
				window.location.replace('/login');
				return;
			}
			message = tr(
				'Nie udało się usunąć konta. Odśwież stronę i sprawdź, na jakim koncie jesteś.',
				'Deletion failed. Reload settings and check the signed-in account.'
			);
		} catch {
			message = tr(
				'Nie udało się potwierdzić usunięcia. Odśwież stronę, aby sprawdzić sesję.',
				'Deletion could not be confirmed. Reload to check your session.'
			);
		}
		pending = false;
	}
</script>

<Section
	title={tr('Twoje dane', 'Your data')}
	description={tr(
		'Wszystkie zapisy i dokumenty w jednym pliku ZIP. Trzymaj go w bezpiecznym miejscu',
		'All records and documents in one ZIP file. Keep it somewhere safe'
	)}
>
	<Button href="/api/account/export" download data-sveltekit-reload
		>{tr('Pobierz moje dane', 'Download my data')}</Button
	>
</Section>

<div class="danger">
	<Card
		tone="danger"
		title={tr('Usuń konto', 'Delete account')}
		description={tr(
			'Na zawsze usuwa zapisy, pliki, połączenia i klucze',
			'Permanently removes your records, files, connections and keys'
		)}
	>
		{#snippet footer()}
			<Button tone="stop" onclick={() => (leaving = true)}
				>{tr('Usuń konto', 'Delete account')}</Button
			>
		{/snippet}
	</Card>
</div>

<Modal
	bind:open={leaving}
	title={tr('Usunąć konto na zawsze?', 'Delete your account permanently?')}
	description={tr(
		'Znikną zapisy, pliki, połączenia, sesje i klucze dostępu. Tego nie da się cofnąć.',
		'Your records, files, connections, sessions and access keys go away. This cannot be undone.'
	)}
	busy={pending}
	error={message || undefined}
	onclose={() => {
		confirmation = '';
		message = '';
	}}
>
	<form id={uid} class="grid gap-4" onsubmit={erase}>
		<p class="text-sm text-secondary">
			{tr(
				'Pobrane kopie i dane u dostawców, takich jak Garmin czy Withings, zostają. Kopie zapasowe serwera wygasają osobno.',
				'Downloaded exports and copies at providers such as Garmin or Withings stay. Server backups expire separately.'
			)}
		</p>
		<Field
			label={`${tr('Wpisz', 'Type')} ${phrase}${tr(', aby potwierdzić', ' to confirm')}`}
			autocomplete="off"
			bind:value={confirmation}
			required
		/>
	</form>
	{#snippet footer()}
		<Button disabled={pending} onclick={() => (leaving = false)}>{tr('Anuluj', 'Cancel')}</Button>
		<Button form={uid} type="submit" tone="stop" disabled={pending || confirmation !== phrase}
			>{tr('Usuń konto na zawsze', 'Delete my account permanently')}</Button
		>
	{/snippet}
</Modal>

<style>
	.danger {
		max-inline-size: 48rem;
		margin-block-start: var(--sui-rhythm-section-gap);
	}
</style>
