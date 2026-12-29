<script lang="ts">
	import { untrack, type Snippet } from 'svelte';
	import { Disclosure, Select } from '@smykla-skalski/sui';
	import { tr } from '$lib/i18n';
	import ObservationAnswer from './ObservationAnswer.svelte';
	import {
		afterStartLabel,
		attempts,
		scales,
		type CheckContext,
		type Morning,
		type Attempt,
		type Entry
	} from './journal';
	import MorningFields from './MorningFields.svelte';
	import Rating from './Rating.svelte';

	let {
		seed,
		sensitive,
		scores = $bindable(),
		morning = $bindable(),
		attempt = $bindable(),
		context = $bindable(),
		children
	}: {
		seed: Entry;
		sensitive: boolean;
		scores: Record<string, number | undefined>;
		morning: Morning;
		attempt: Entry['activity_attempt'];
		context: CheckContext;
		/** Another disclosure that belongs under the questions. */
		children?: Snippet;
	} = $props();

	const core = ['energy', 'sleepiness', 'mood'];
	const owner = $derived(seed.source === 'doctorine');
	const general = $derived(
		!seed.provenance && !seed.activity_attempt && seed.scores?.pleasure !== undefined && !attempt
	);
	const more = $derived(
		Object.keys(scales()).filter(
			(field) =>
				!core.includes(field) &&
				!['directed_focus', 'switch_difficulty', 'sensory_overload'].includes(field) &&
				!(owner && ['morning_rest', 'getting_up', 'morning_drive'].includes(field)) &&
				field !== 'pleasure' &&
				(field !== 'libido' || (owner && sensitive)) &&
				(field !== 'desire_to_act' || owner)
		)
	);
	let open = $state(
		untrack(
			() =>
				!!seed.activity_attempt ||
				Object.values(context).some((value) => value !== undefined) ||
				Object.keys(seed.scores ?? {}).some((field) => !core.includes(field))
		)
	);
</script>

<div class="core">
	{#each core as field (field)}
		<Rating {field} bind:value={scores[field]} />
	{/each}
</div>
<div>
	{#if owner}
		<MorningFields {seed} bind:morning bind:scores />
	{/if}
	<Disclosure summary={tr('Więcej pytań', 'More questions')} bind:open>
		<div class="more">
			{#each more as field (field)}
				<Rating {field} bind:value={scores[field]} />
			{/each}
			{#if owner}
				<ObservationAnswer field="yawned" bind:value={context.yawned} />
				<ObservationAnswer field="bored" bind:value={context.bored} />
				<ObservationAnswer field="uneasy" bind:value={context.uneasy} />
				<label class="field-label"
					><span
						>{tr(
							'Czy udało się zacząć jakąś czynność?',
							'Did you manage to start an activity?'
						)}</span
					>
					<Select
						value={attempt ?? ''}
						options={[
							{ value: '', label: tr('Bez odpowiedzi', 'No answer') },
							...Object.entries(attempts()).map(([value, label]) => ({ value, label }))
						]}
						onchange={(event) => {
							attempt = (event.currentTarget.value || undefined) as Attempt | undefined;
							scores.pleasure = undefined;
							context.after_start_difficulty = undefined;
						}}
					/>
				</label>
			{/if}
			{#if attempt === 'attempted'}
				<Rating
					field="initiation_difficulty"
					label={afterStartLabel()}
					bind:value={context.after_start_difficulty}
				/>
				<Rating
					field="pleasure"
					label={tr('Przyjemność po rozpoczęciu', 'Enjoyment after starting')}
					bind:value={scores.pleasure}
				/>
			{:else if general || !owner}
				<Rating
					field="pleasure"
					label={tr('Ogólna przyjemność (starsza skala)', 'General enjoyment (older scale)')}
					bind:value={scores.pleasure}
				/>
			{/if}
		</div>
	</Disclosure>
	{@render children?.()}
</div>

<style>
	.core,
	.more {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 16rem), 1fr));
		gap: var(--sui-space-5) var(--sui-space-8);
	}
</style>
