<script lang="ts">
	import { untrack } from 'svelte';
	import { Disclosure } from '@smykla-skalski/sui';
	import { tr } from '$lib/i18n';
	import { morningQuestions, wakeOptions, type Morning, type Entry } from './journal';
	import Rating from './Rating.svelte';
	let {
		seed,
		morning = $bindable(),
		scores = $bindable()
	}: { seed: Entry; morning: Morning; scores: Record<string, number | undefined> } = $props();
	const ratings = ['morning_rest', 'getting_up', 'morning_drive'];
	let open = $state(
		untrack(() => !!seed.morning || ratings.some((field) => scores[field] !== undefined))
	);
	const questions = $derived(morningQuestions());
	const keys = Object.keys(morningQuestions()) as (keyof ReturnType<typeof morningQuestions>)[];
</script>

<Disclosure summary={tr('Poranek', 'Morning')} bind:open>
	<div class="grid gap-5">
		{#each ratings as field (field)}
			<Rating {field} bind:value={scores[field]} />
		{/each}
		<label class="field-label"
			><span>{tr('Jak się obudziłeś?', 'How did you wake up?')}</span>
			<select class="native-field" bind:value={morning.wake}>
				<option value={undefined}>{tr('Bez odpowiedzi', 'No answer')}</option>
				{#each Object.entries(wakeOptions()) as [key, label] (key)}
					<option value={key}>{label}</option>
				{/each}
			</select></label
		>
		<label class="field-label"
			><span>{tr('Ile razy odłożyłeś budzik?', 'How many times did you snooze the alarm?')}</span>
			<input
				class="native-field"
				type="number"
				inputmode="numeric"
				min="0"
				max="99"
				bind:value={morning.snoozes}
			/></label
		>
		<label class="field-label"
			><span>{tr('Ile minut minęło od pobudki?', 'Minutes since waking')}</span>
			<input
				class="native-field"
				type="number"
				inputmode="numeric"
				min="0"
				max="1439"
				bind:value={morning.awake_minutes}
			/></label
		>
		{#each keys as key (key)}
			<label class="field-label"
				><span>{questions[key]}</span>
				<select class="native-field" bind:value={morning[key]}>
					<option value={undefined}>{tr('Bez odpowiedzi', 'No answer')}</option>
					<option value={true}>{tr('Tak', 'Yes')}</option>
					<option value={false}>{tr('Nie', 'No')}</option>
				</select></label
			>
		{/each}
	</div>
</Disclosure>
