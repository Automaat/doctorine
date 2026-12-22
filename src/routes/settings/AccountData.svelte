<script lang="ts">
	import { Button, FormError, Section, TextInput } from '@smykla-skalski/sui';
	let { user }: { user: { id: number; username: string } } = $props();
	let confirmation = $state('');
	let message = $state('');
	let pending = $state(false);
	let phrase = $derived('DELETE ' + user.username);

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
						'Account removed. File cleanup is pending. Contact the installation operator.'
					);
				window.location.replace('/login');
				return;
			}
			message = 'Deletion failed. Reload settings and check the signed-in account.';
		} catch {
			message = 'Deletion could not be confirmed. Reload to check your session.';
		}
		pending = false;
	}
</script>

<Section title="Your account data"
	><div class="space-y-4">
		<p>
			Download your records as JSON Lines and original documents in a ZIP file. Store this private
			archive securely.
		</p>
		<Button href="/api/account/export" download data-sveltekit-reload>Download my data</Button>
		<details>
			<summary class="cursor-pointer font-semibold">Delete account</summary>
			<form class="mt-4 space-y-3" onsubmit={erase}>
				<p>
					This permanently removes your records, uploaded files, connections, sessions and access
					tokens from Doctorine. Provider copies and downloaded exports remain. Backups expire
					separately.
				</p>
				<label class="field-label"
					>Type <strong>{phrase}</strong> to confirm
					<TextInput autocomplete="off" bind:value={confirmation} required />
				</label>
				<Button type="submit" disabled={pending || confirmation !== phrase} tone="stop"
					>Delete my account permanently</Button
				>
				{#if message}<FormError {message} />{/if}
			</form>
		</details>
	</div></Section
>
