<script lang="ts">
	import { tr } from '$lib/i18n';
	import { observationQuestions } from './journal';

	let {
		field,
		value = $bindable()
	}: {
		field: keyof ReturnType<typeof observationQuestions>;
		value?: boolean;
	} = $props();
</script>

<label class="field-label">
	<span>{observationQuestions()[field]}</span>
	<select class="native-field" bind:value>
		<option value={undefined}>{tr('Bez odpowiedzi', 'No answer')}</option>
		<option value={true}>{tr('Tak', 'Yes')}</option>
		<option value={false}>{tr('Nie', 'No')}</option>
	</select>
</label>
