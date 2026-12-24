<script lang="ts">
	import { untrack } from 'svelte';
	import { Button, Checkbox, Disclosure, TextInput, Textarea } from '@smykla-skalski/sui';
	import { tr } from '$lib/i18n';
	import RequirementPicker from '$lib/RequirementPicker.svelte';
	import { parseRequirements, suggestions, type TestNames } from '$lib/testOrders';
	import type { TestOrder } from '$lib/types';

	let {
		order,
		names = {},
		save,
		busy
	}: {
		order?: TestOrder;
		names?: TestNames;
		save: (body: object) => Promise<void>;
		busy: boolean;
	} = $props();
	const templates = $derived(suggestions());
	let template = $state(-1);
	let reason = $state(untrack(() => order?.reason ?? ''));
	let groups = $state(untrack(() => order?.requirements ?? []));
	let months = $state(untrack(() => order?.cadence_months ?? 0));
	let picker: ReturnType<typeof RequirementPicker>;
	let failure = $state('');
	let key: string | undefined;
	let lastPayload: string | undefined;

	function start(index: number) {
		template = index;
		const chosen = templates[index];
		reason = chosen?.[0] ?? '';
		groups = chosen ? parseRequirements(chosen[1]) : [];
		months = chosen?.[2] ?? 0;
	}

	async function submit(event: SubmitEvent & { currentTarget: HTMLFormElement }) {
		event.preventDefault();
		const data = new FormData(event.currentTarget);
		const requirements = picker.commit();
		failure = requirements.length
			? ''
			: tr('Dodaj co najmniej jeden wynik', 'Add at least one result');
		if (failure) return;
		const plan = {
			reason,
			requirements,
			due_on: data.get('due') || null,
			cadence_months: Number(months),
			manual_only: data.has('manual'),
			preparation: data.get('preparation')
		};
		if (order) {
			await save({ plan });
			return;
		}
		const payload = { ...plan, source: 'user', starts_on: data.get('start') || null };
		const fingerprint = JSON.stringify(payload);
		if (!key || fingerprint !== lastPayload)
			key = crypto.getRandomValues(new Uint32Array(4)).join('-');
		lastPayload = fingerprint;
		await save({ ...payload, request_key: key });
	}
</script>

<form
	aria-label={order ? tr('Edytuj badanie', 'Edit follow-up') : tr('Nowe badanie', 'New follow-up')}
	class="grid gap-4"
	onsubmit={submit}
>
	{#if !order}
		<label class="field-label"
			><span>{tr('Zacznij od gotowego zestawu', 'Start from a suggestion')}</span>
			<select
				class="native-field"
				value={template}
				onchange={(event) => start(Number(event.currentTarget.value))}
			>
				<option value={-1}>{tr('Własny plan', 'Custom follow-up')}</option>
				{#each templates as [name], i (name)}
					<option value={i}>{name}</option>
				{/each}
			</select>
		</label>
	{/if}
	<label class="field-label"
		><span>{tr('Nazwa lub powód', 'Name or reason')}</span>
		<TextInput bind:value={reason} required />
	</label>
	<RequirementPicker
		bind:this={picker}
		label={tr('Potrzebne wyniki', 'Required results')}
		bind:groups
		{names}
		error={failure}
	/>
	<div class="grid gap-4 sm:grid-cols-2">
		<label class="field-label"
			><span>{tr('Termin (opcjonalnie)', 'Due date (optional)')}</span>
			<input class="native-field" type="date" name="due" value={order?.due_on ?? ''} />
		</label>
		<label class="field-label"
			><span>{tr('Powtarzaj co ile miesięcy', 'Repeat after completion (months)')}</span>
			<TextInput type="number" min="0" max="1200" required bind:value={months} />
			<span class="text-sm font-normal"
				>{tr('0 oznacza badanie jednorazowe', 'Use 0 for a one-time order')}</span
			>
		</label>
	</div>
	<label class="field-label"
		><span>{tr('Jak się przygotować', 'Preparation instructions')}</span>
		<Textarea name="preparation" rows={3} value={order?.preparation ?? ''} />
	</label>
	<Disclosure
		summary={tr('Więcej opcji', 'More options')}
		open={untrack(() => order?.manual_only ?? false)}
	>
		<div class="grid gap-4">
			{#if !order}
				<label class="field-label"
					><span>{tr('Przyjmuj wyniki od dnia', 'Accept results from')}</span>
					<input class="native-field" type="date" name="start" />
					<span class="text-sm font-normal">{tr('Domyślnie od dziś', 'Defaults to today')}</span>
				</label>
			{/if}
			<Checkbox name="manual" checked={order?.manual_only ?? false}
				>{tr('Zawsze potwierdzam ręcznie', 'Confirm manually only')}</Checkbox
			>
		</div>
	</Disclosure>
	<div class="flex justify-end">
		<Button type="submit" loading={busy} tone="signal"
			>{order ? tr('Zapisz zmiany', 'Save changes') : tr('Dodaj do planu', 'Enable plan')}</Button
		>
	</div>
</form>
