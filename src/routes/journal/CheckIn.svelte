<script lang="ts">
	import { attempts, scales, type Entry } from './journal';
	import Rating from './Rating.svelte';

	let {
		seed,
		sensitive,
		scores = $bindable(),
		attempt = $bindable(),
		compact = false
	}: {
		seed: Entry;
		sensitive: boolean;
		scores: Record<string, number | undefined>;
		attempt: Entry['activity_attempt'];
		compact?: boolean;
	} = $props();

	const core = ['energy', 'sleepiness', 'mood'];
	const owner = $derived(seed.source === 'doctorine');
	const general = $derived(
		!seed.provenance && !seed.activity_attempt && seed.scores?.pleasure !== undefined && !attempt
	);
</script>

<fieldset class="space-y-3">
	<legend class="mb-2 text-sm"
		>Każde pytanie możesz pominąć. Im wyższa ocena, tym więcej danej cechy lub lepsza ocena dnia czy
		nastroju.</legend
	>
	<div class="grid gap-3 sm:grid-cols-3">
		{#each core as field}
			<Rating {field} bind:value={scores[field]} />
		{/each}
	</div>
	<details open={!compact}>
		<summary class="cursor-pointer">Więcej pytań (opcjonalnie)</summary>
		<div class="mt-3 grid gap-3 sm:grid-cols-2">
			{#each Object.keys(scales) as field}
				{#if !core.includes(field) && field !== 'pleasure' && (field !== 'libido' || (owner && sensitive)) && (field !== 'desire_to_act' || owner)}
					<Rating {field} bind:value={scores[field]} />
				{/if}
			{/each}
		</div>
		<div class="mt-3 grid gap-3 sm:grid-cols-2">
			{#if owner}
				<label class="field-label"
					>Czy udało się zacząć czynność?
					<select
						class="native-field"
						bind:value={attempt}
						onchange={() => {
							scores.pleasure = undefined;
						}}
					>
						<option value={undefined}>Pomiń</option>
						{#each Object.entries(attempts) as [key, label]}
							<option value={key}>{label}</option>
						{/each}
					</select>
				</label>
			{/if}
			{#if attempt === 'attempted'}
				<Rating field="pleasure" label="Przyjemność po rozpoczęciu" bind:value={scores.pleasure} />
			{:else if general || !owner}
				<Rating
					field="pleasure"
					label="Ogólna przyjemność (wcześniejsza skala)"
					bind:value={scores.pleasure}
				/>
			{/if}
		</div>
	</details>
</fieldset>
