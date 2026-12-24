<script lang="ts">
	import { Button, ChoiceCards, FormError, Section } from '@smykla-skalski/sui';
	import { decisions } from '$lib/experiments';
	import { tr } from '$lib/i18n';

	let {
		saving,
		decide
	}: {
		saving: boolean;
		/** Saves the final decision. A rejection shows its message beside the button. */
		decide: (decision: string) => Promise<void>;
	} = $props();

	let decision = $state<string | null>(null);
	let failure = $state('');

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (!decision) return;
		failure = '';
		try {
			await decide(decision);
		} catch (error) {
			failure = error instanceof Error ? error.message : String(error);
		}
	}
</script>

<Section title={tr('Twoja decyzja', 'Your decision')}>
	<form class="grid gap-4" onsubmit={submit}>
		<ChoiceCards
			label={tr('Co dalej z tym nawykiem?', 'What happens to this habit?')}
			name="decision"
			options={Object.entries(decisions()).map(([value, words]) => ({ value, ...words }))}
			bind:value={decision}
			required
			requiredLabel=""
			validationMessage={tr('Wybierz jedną odpowiedź', 'Choose one answer')}
			hint={tr('Po zapisaniu wpisów nie da się już zmienić', 'Saving locks your entries')}
			disabled={saving}
		/>
		{#if failure}<FormError message={failure} />{/if}
		<div>
			<Button type="submit" loading={saving} tone="signal"
				>{tr('Zapisz decyzję', 'Save decision')}</Button
			>
		</div>
	</form>
</Section>
