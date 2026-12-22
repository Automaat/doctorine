<script lang="ts">
	import { Button, Checkbox, TextInput, Textarea } from '@smykla-skalski/sui';
	import type { TestOrder } from '$lib/types';
	import { parseRequirements, suggestions } from '$lib/testOrders';

	let {
		order,
		save,
		busy
	}: { order?: TestOrder; save: (body: object) => Promise<void>; busy: boolean } = $props();
	let template = $state(-1);
	let suggestion = $derived(suggestions[template]);
	let key: string | undefined;
	let lastPayload: string | undefined;

	async function submit(event: SubmitEvent & { currentTarget: HTMLFormElement }) {
		event.preventDefault();
		const data = new FormData(event.currentTarget);
		const plan = {
			reason: data.get('reason'),
			requirements: parseRequirements(String(data.get('requirements'))),
			due_on: data.get('due') || null,
			cadence_months: Number(data.get('months')),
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
	aria-label={order ? 'Edit follow-up' : 'New follow-up'}
	class="mt-3 grid gap-3 sm:grid-cols-2"
	onsubmit={submit}
>
	{#if !order}
		<label class="field-label sm:col-span-2"
			>Start from a suggestion
			<select class="native-field" bind:value={template}>
				<option value={-1}>Custom follow-up</option>
				{#each suggestions as [name], i}
					<option value={i}>{name}</option>
				{/each}
			</select>
			<span class="text-xs text-secondary">Nothing is scheduled until you enable this plan.</span>
		</label>
	{/if}
	{#key template}
		<label class="field-label sm:col-span-2"
			>Name or reason
			<TextInput name="reason" value={order?.reason ?? suggestion?.[0] ?? ''} required />
		</label>
		<label class="field-label sm:col-span-2"
			>Required result keys
			<Textarea
				name="requirements"
				required
				rows={2}
				value={order?.requirements.map((g) => g.join('|')).join(', ') ?? suggestion?.[1] ?? ''}
			/>
			<span class="text-xs text-secondary"
				>Separate required results with commas and alternatives with |. Example: tsh, alt|alat</span
			>
		</label>
		<label class="field-label"
			>Due date (optional)
			<input class="native-field" type="date" name="due" value={order?.due_on ?? ''} />
		</label>
		<label class="field-label"
			>Repeat after completion (months)
			<TextInput
				type="number"
				min="0"
				max="1200"
				name="months"
				required
				value={order?.cadence_months ?? suggestion?.[2] ?? 0}
			/>
			<span class="text-xs text-secondary">Use 0 for a one-time order.</span>
		</label>
	{/key}
	{#if !order}
		<label class="field-label"
			>Accept results from
			<input class="native-field" type="date" name="start" />
			<span class="text-xs text-secondary">Defaults to today (UTC).</span>
		</label>
	{/if}
	<Checkbox name="manual" checked={order?.manual_only ?? false}>Confirm manually only</Checkbox>
	<label class="field-label sm:col-span-2"
		>Preparation instructions
		<Textarea name="preparation" rows={2} value={order?.preparation ?? ''} />
	</label>
	<Button type="submit" disabled={busy} class="w-fit" tone="signal"
		>{order ? 'Save changes' : 'Enable plan'}</Button
	>
</form>
