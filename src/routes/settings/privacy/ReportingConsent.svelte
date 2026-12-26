<script lang="ts">
	import { Button } from '@smykla-skalski/sui';
	import { tr } from '$lib/i18n';
	import type { Consent, HistoryChoice } from './consents';

	type Choice = HistoryChoice | 'off';

	let {
		consent,
		id,
		describedby,
		busy,
		onsave
	}: {
		consent: Consent;
		id: string;
		describedby?: string;
		busy: boolean;
		onsave: (choice: Choice) => Promise<void>;
	} = $props();

	const labels = $derived({
		off: tr('Wyłączone', 'Off'),
		new: tr('Tylko od teraz', 'From now on'),
		all: tr('Także wcześniejsze', 'Include past ratings')
	});
	const saved = $derived(consent.granted ? (consent.history ?? 'off') : 'off');
	let select: HTMLSelectElement;
	let draft = $state<{ choice: Choice; revision: number }>();
	let saving = $state(false);
	// A refresh from a different setting can also bring in a newer reporting decision.
	const pending = $derived(
		saving || draft?.revision === consent.revision ? draft?.choice : undefined
	);

	async function confirmChoice(event: MouseEvent) {
		if (!pending || busy || saving) return;
		const button = event.currentTarget;
		saving = true;
		await onsave(pending);
		// The confirmation disappears. Keep focus here only if the user stayed on it.
		if (document.activeElement === button) select.focus();
		draft = undefined;
		saving = false;
	}
</script>

<div class="grid min-w-0 gap-2">
	<select
		bind:this={select}
		class="native-field"
		{id}
		aria-describedby={[describedby, pending && id + '-saved'].filter(Boolean).join(' ')}
		aria-disabled={saving || undefined}
		value={pending ?? saved}
		onchange={(event) => {
			const choice = event.currentTarget.value;
			if (saving) {
				event.currentTarget.value = pending ?? saved;
			} else if (choice === 'new' || choice === 'all' || choice === 'off') {
				draft = choice === saved ? undefined : { choice, revision: consent.revision };
			}
		}}
	>
		<option value="off">{labels.off}</option>
		<option value="new">{labels.new}</option>
		<option value="all">{labels.all}</option>
	</select>
	{#if pending}
		<span class="text-sm text-secondary" id={id + '-saved'}>
			{tr('Zapisano', 'Saved')} · {labels[saved]}
		</span>
		<Button loading={saving} aria-disabled={busy} onclick={confirmChoice}>
			{tr(`Zapisz „${labels[pending]}”`, `Save “${labels[pending]}”`)}
		</Button>
	{/if}
</div>
