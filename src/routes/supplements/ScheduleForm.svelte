<script lang="ts">
	import { Button, Checkbox, Field, FormError, TextInput, Textarea } from '@smykla-skalski/sui';
	import { untrack } from 'svelte';
	import { api, ApiError } from '$lib/apiClient';
	import type { Supplement } from '$lib/types';
	import {
		units,
		localDate,
		correctionMinimum,
		type Revision,
		type Evidence,
		type Quantity,
		type Component
	} from '$lib/supplements';

	let {
		item,
		action,
		correction = false,
		evidence,
		close
	}: {
		item?: Supplement;
		action: Revision['action'];
		correction?: boolean;
		evidence: Evidence[];
		close: (saved: boolean) => void;
	} = $props();
	const latest = untrack(() => item?.history.at(-1));
	const previous = untrack(() => item?.history.findLast((v) => v.plan));
	const plan = previous?.plan;
	const correcting = untrack(() => correction);
	const minimum = untrack(() =>
		correcting && item ? correctionMinimum(item.history) : latest?.effective_on
	);
	const initialDate =
		latest && (correcting || latest.effective_on > localDate()) ? latest.effective_on : localDate();
	const keepAnchor = untrack(() =>
		correcting ? plan?.anchor !== initialDate : action === 'change' || action === 'resume'
	);
	let date = $state(initialDate);
	let anchor = $state(keepAnchor ? plan?.anchor : undefined);
	let textOnly = $state(false);
	let alternating = $state(Boolean(plan?.b));
	let product = $state<Quantity>(plan ? { ...plan.product } : { amount: '', unit: '' });
	let components = $state<Component[]>(plan?.components?.map((c) => ({ ...c })) ?? []);
	let doses = $state(
		[plan?.a, plan?.b].map((d) => ({
			servings: d?.servings ?? '',
			times: d?.times?.join(', ') ?? ''
		}))
	);
	let selected = $state<number[]>(
		correcting
			? [...(latest?.result_ids ?? [])]
			: keepAnchor
				? [...(previous?.result_ids ?? [])]
				: []
	);
	let saving = $state(false);
	let error = $state('');
	let active = $derived(action !== 'pause' && action !== 'stop');

	function dose(i: number) {
		const { servings, times } = doses[i];
		return { servings: servings.trim(), times: times.trim() ? times.trim().split(/[,\s]+/) : [] };
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (saving) return;
		const form = new FormData(event.currentTarget as HTMLFormElement);
		const change = {
			action,
			...(correcting ? { correction: true } : {}),
			effective_on: date,
			result_ids: selected,
			plan: active
				? {
						anchor: alternating ? (anchor ?? date) : date,
						purpose: form.get('purpose'),
						product,
						components,
						a: dose(0),
						b: alternating ? dose(1) : null
					}
				: null
		};
		saving = true;
		error = '';
		try {
			if (item) {
				await api.post(`/api/supplements/${item.id}/revisions`, {
					...change,
					revision: latest?.revision ?? 0
				});
			} else {
				await api.post('/api/supplements', {
					name: form.get('name'),
					notes: form.get('notes'),
					...(textOnly
						? { value: form.get('value'), frequency: form.get('frequency') }
						: { start: change })
				});
			}
			close(true);
		} catch (e) {
			error = e instanceof ApiError ? e.message : 'Save failed. Check the history before retrying.';
		} finally {
			saving = false;
		}
	}
</script>

{#snippet amount(q: Quantity, label: string)}
	<label class="field-label"
		><span>{label} per serving</span>
		<TextInput
			inputmode="decimal"
			pattern={'[0-9]{1,9}([.][0-9]{1,6})?'}
			placeholder="Unknown"
			bind:value={q.amount}
		/>
	</label>
	<label class="field-label"
		><span>{label} unit</span>
		<select class="native-field" bind:value={q.unit}
			><option value="">Unknown</option>
			{#each units as unit}<option>{unit}</option>{/each}
		</select>
	</label>
{/snippet}

<form class="space-y-4 rounded-md border border-accent bg-surface p-4" onsubmit={save}>
	<h2 class="font-semibold">
		{item
			? `${correcting ? 'Correct ' + action : action[0].toUpperCase() + action.slice(1)} · ${item.name}`
			: 'New supplement'}
	</h2>
	{#if !item}
		<div class="grid gap-3 sm:grid-cols-2">
			<label class="field-label">
				<span>Name</span>
				<TextInput name="name" maxlength={200} required />
			</label>
			<label class="field-label"><span>Notes</span><Textarea name="notes" rows={2} /></label>
		</div>
		<Checkbox bind:checked={textOnly}>Record as free text</Checkbox>
	{/if}
	{#if textOnly}
		<div class="grid gap-3 sm:grid-cols-2">
			<Field label="Value" name="value" maxlength={120} required />
			<Field label="How often" name="frequency" maxlength={120} required />
		</div>
	{:else}
		<div class="grid gap-3 sm:grid-cols-2">
			<label class="field-label"
				><span>Effective date</span><input
					type="date"
					class="native-field"
					required
					min={minimum}
					bind:value={date}
				/></label
			>
			{#if active}
				<Field label="Purpose" name="purpose" maxlength={1000} value={plan?.purpose ?? ''} />
			{/if}
		</div>
		{#if active}
			<fieldset class="space-y-3">
				<legend class="font-semibold">Schedule</legend>
				<div class="grid gap-3 sm:grid-cols-2">
					<label class="field-label"
						><span>Repeat</span><select class="native-field" bind:value={alternating}>
							<option value={false}>Daily</option><option value={true}>Alternate A/B</option>
						</select></label
					>
					{#if alternating}
						<label class="field-label"
							><span>Day A anchor</span><input
								type="date"
								class="native-field"
								required
								max={date}
								value={anchor ?? date}
								oninput={(e) => (anchor = e.currentTarget.value)}
							/></label
						>
					{/if}
				</div>
				<p class="text-sm text-secondary">
					Enter total servings for each day, regardless of the number of times. Leave unknown
					amounts blank. Use 0 for a day off.
				</p>
				{#each doses.slice(0, alternating ? 2 : 1) as d, i}
					{const label = $derived(alternating ? (i === 0 ? 'Day A' : 'Day B') : 'Daily')}
					<div class="grid gap-3 sm:grid-cols-2">
						<label class="field-label"
							><span>{label} servings</span><TextInput
								inputmode="decimal"
								placeholder="Unknown"
								bind:value={d.servings}
							/></label
						>
						<label class="field-label"
							><span>{label} times (optional)</span><TextInput
								placeholder="08:00, 18:00"
								bind:value={d.times}
							/></label
						>
					</div>
				{/each}
			</fieldset>
			<fieldset class="space-y-3">
				<legend class="font-semibold">Product and active ingredients</legend>
				<div class="grid grid-cols-2 gap-3">{@render amount(product, 'Product')}</div>
				<p class="text-sm text-secondary">
					Record each active ingredient separately, including EPA and DHA. Mark elemental amounts
					only when specified on the label.
				</p>
				{#each components as component, i}
					<div class="grid grid-cols-2 gap-3 rounded-md bg-canvas p-3 md:grid-cols-3">
						<label class="field-label col-span-2 md:col-span-1"
							><span>Ingredient {i + 1}</span><TextInput
								maxlength={120}
								bind:value={component.name}
								required
							/></label
						>
						{@render amount(component, `Ingredient ${i + 1}`)}
						<Checkbox bind:checked={component.elemental}>Elemental</Checkbox>
						<Button
							type="button"
							onclick={() => components.splice(i, 1)}
							class="justify-self-end md:col-span-2"
							tone="stop-quiet">Remove ingredient</Button
						>
					</div>
				{/each}
				<Button
					type="button"
					disabled={components.length >= 50}
					onclick={() => components.push({ name: '', elemental: false, amount: '', unit: '' })}
					>Add ingredient</Button
				>
			</fieldset>
		{/if}
		{#if evidence.length}
			<details>
				<summary class="cursor-pointer text-sm font-semibold"
					>Confirmed results ({selected.length} linked)</summary
				>
				<div class="mt-2 max-h-48 space-y-2 overflow-auto">
					{#each evidence as result}
						<label class="flex items-center gap-2 text-sm"
							><input type="checkbox" class="group-check" value={result.id} bind:group={selected} />
							{result.exam_date} · {result.name} ({result.test_key}) · Exam #{result.examination_id}</label
						>
					{/each}
				</div>
			</details>
		{:else}
			<p class="text-sm text-secondary">No confirmed results available to link.</p>
		{/if}
	{/if}
	<div class="flex flex-wrap gap-3">
		<Button type="submit" disabled={saving} tone="signal"
			>{saving ? 'Saving…' : item ? 'Save revision' : 'Add supplement'}</Button
		>
		<Button type="button" onclick={() => close(false)} disabled={saving}>Cancel</Button>
	</div>
	{#if error}<FormError message={error} />{/if}
</form>
