<script lang="ts">
	import type { Snippet } from 'svelte';
	import { Button, Modal } from '@smykla-skalski/sui';
	import { tr } from '$lib/i18n';

	const uid = $props.id();

	let {
		open = $bindable(false),
		title,
		description,
		size = 'dialog',
		submitLabel,
		save,
		children
	}: {
		open?: boolean;
		title: string;
		description?: string;
		size?: 'dialog' | 'inspector' | 'wide';
		/** A verb phrase naming the result, such as "Dodaj pomiar". */
		submitLabel: string;
		/** Saves the form. Resolving closes the dialog; throwing keeps it open and shows the message. */
		save: (form: FormData, element: HTMLFormElement) => Promise<void>;
		/** The fields. They mount each time the dialog opens, so every visit starts clean. */
		children: Snippet;
	} = $props();

	let busy = $state(false);
	let failure = $state('');
	let changed = $state(false);

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (busy) return;
		const element = event.currentTarget as HTMLFormElement;
		const form = new FormData(element);
		busy = true;
		failure = '';
		try {
			await save(form, element);
			open = false;
		} catch (error) {
			failure =
				error instanceof Error ? error.message : tr('Nie udało się zapisać', 'Could not save');
		} finally {
			busy = false;
		}
	}

	/**
	 * SUI fields cancel the browser's own refusal, so the browser would skip them and move focus to
	 * the first native field instead of the first wrong one. Only the first wrong control reports.
	 */
	function firstOnly(event: Event & { currentTarget: HTMLFormElement }) {
		const first = [...event.currentTarget.elements].find(
			(control) => 'validity' in control && !(control as HTMLInputElement).validity.valid
		);
		if (event.target !== first) event.preventDefault();
	}

	function mayClose() {
		return (
			!changed ||
			confirm(tr('Odrzucić niezapisane zmiany?', 'Discard the changes you have not saved?'))
		);
	}
</script>

<!--
@component
A form in a dialog, for adding or editing one record without leaving its list. It keeps the reader's
words when a save fails and asks before throwing typed work away.
-->
<Modal
	bind:open
	{title}
	{description}
	{size}
	{busy}
	error={failure || undefined}
	beforeClose={mayClose}
	onclose={() => {
		failure = '';
		changed = false;
	}}
>
	{#if open}
		<form
			id={uid}
			class="grid gap-4"
			onsubmit={submit}
			oninvalidcapture={firstOnly}
			oninput={() => (changed = true)}
		>
			{@render children()}
		</form>
	{/if}
	{#snippet footer()}
		<Button
			type="button"
			disabled={busy}
			onclick={() => {
				if (mayClose()) open = false;
			}}>{tr('Anuluj', 'Cancel')}</Button
		>
		<Button type="submit" form={uid} tone="signal" loading={busy}>{submitLabel}</Button>
	{/snippet}
</Modal>
