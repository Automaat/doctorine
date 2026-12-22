<script lang="ts">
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
	<label class="label"
		><span>{label} per serving</span>
		<input
			class="input"
			inputmode="decimal"
			pattern={'[0-9]{1,9}([.][0-9]{1,6})?'}
			placeholder="Unknown"
			bind:value={q.amount}
		/>
	</label>
	<label class="label"
		><span>{label} unit</span>
		<select class="select" bind:value={q.unit}
			><option value="">Unknown</option>
			{#each units as unit}<option>{unit}</option>{/each}
		</select>
	</label>
{/snippet}

<form class="space-y-4 rounded-md border border-primary-300 bg-white p-4" onsubmit={save}>
	<h2 class="font-semibold">
		{item
			? `${correcting ? 'Correct ' + action : action[0].toUpperCase() + action.slice(1)} · ${item.name}`
			: 'New supplement'}
	</h2>
	{#if !item}
		<div class="grid gap-3 sm:grid-cols-2">
			<label class="label"
				><span>Name</span><input class="input" name="name" maxlength="200" required /></label
			>
			<label class="label"
				><span>Notes</span><textarea class="textarea" name="notes" rows="2"></textarea></label
			>
		</div>
		<label class="flex items-center gap-2 text-sm"
			><input type="checkbox" class="checkbox" bind:checked={textOnly} /> Record as free text</label
		>
	{/if}
	{#if textOnly}
		<div class="grid gap-3 sm:grid-cols-2">
			<label class="label"
				><span>Value</span><input name="value" class="input" maxlength="120" required /></label
			>
			<label class="label"
				><span>How often</span><input
					name="frequency"
					class="input"
					maxlength="120"
					required
				/></label
			>
		</div>
	{:else}
		<div class="grid gap-3 sm:grid-cols-2">
			<label class="label"
				><span>Effective date</span><input
					type="date"
					class="input"
					required
					min={minimum}
					bind:value={date}
				/></label
			>
			{#if active}
				<label class="label"
					><span>Purpose</span><input
						class="input"
						name="purpose"
						maxlength="1000"
						value={plan?.purpose ?? ''}
					/></label
				>
			{/if}
		</div>
		{#if active}
			<fieldset class="space-y-3">
				<legend class="font-semibold">Schedule</legend>
				<div class="grid gap-3 sm:grid-cols-2">
					<label class="label"
						><span>Repeat</span><select class="select" bind:value={alternating}>
							<option value={false}>Daily</option><option value={true}>Alternate A/B</option>
						</select></label
					>
					{#if alternating}
						<label class="label"
							><span>Day A anchor</span><input
								type="date"
								class="input"
								required
								max={date}
								value={anchor ?? date}
								oninput={(e) => (anchor = e.currentTarget.value)}
							/></label
						>
					{/if}
				</div>
				<p class="text-sm text-surface-700">
					Enter total servings for each day, regardless of the number of times. Leave unknown
					amounts blank. Use 0 for a day off.
				</p>
				{#each doses.slice(0, alternating ? 2 : 1) as d, i}
					{const label = $derived(alternating ? (i === 0 ? 'Day A' : 'Day B') : 'Daily')}
					<div class="grid gap-3 sm:grid-cols-2">
						<label class="label"
							><span>{label} servings</span><input
								class="input"
								inputmode="decimal"
								placeholder="Unknown"
								bind:value={d.servings}
							/></label
						>
						<label class="label"
							><span>{label} times (optional)</span><input
								class="input"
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
				<p class="text-sm text-surface-700">
					Record each active ingredient separately, including EPA and DHA. Mark elemental amounts
					only when specified on the label.
				</p>
				{#each components as component, i}
					<div class="grid grid-cols-2 gap-3 rounded-md bg-surface-50 p-3 md:grid-cols-3">
						<label class="label col-span-2 md:col-span-1"
							><span>Ingredient {i + 1}</span><input
								class="input"
								maxlength="120"
								bind:value={component.name}
								required
							/></label
						>
						{@render amount(component, `Ingredient ${i + 1}`)}
						<label class="flex items-center gap-2 text-sm"
							><input type="checkbox" class="checkbox" bind:checked={component.elemental} /> Elemental</label
						>
						<button
							type="button"
							class="justify-self-end text-sm font-semibold text-error-700 md:col-span-2"
							onclick={() => components.splice(i, 1)}>Remove ingredient</button
						>
					</div>
				{/each}
				<button
					type="button"
					class="btn preset-outlined-surface-300"
					disabled={components.length >= 50}
					onclick={() => components.push({ name: '', elemental: false, amount: '', unit: '' })}
					>Add ingredient</button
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
							><input type="checkbox" class="checkbox" value={result.id} bind:group={selected} />
							{result.exam_date} · {result.name} ({result.test_key}) · Exam #{result.examination_id}</label
						>
					{/each}
				</div>
			</details>
		{:else}
			<p class="text-sm text-surface-700">No confirmed results available to link.</p>
		{/if}
	{/if}
	<div class="flex flex-wrap gap-3">
		<button class="btn preset-filled-primary-500" type="submit" disabled={saving}
			>{saving ? 'Saving…' : item ? 'Save revision' : 'Add supplement'}</button
		>
		<button
			class="btn preset-outlined-surface-300"
			type="button"
			onclick={() => close(false)}
			disabled={saving}>Cancel</button
		>
	</div>
	{#if error}<p role="alert" class="text-sm text-error-700">{error}</p>{/if}
</form>
