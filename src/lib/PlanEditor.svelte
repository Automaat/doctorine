<script lang="ts">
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
		<label class="label sm:col-span-2"
			>Start from a suggestion
			<select class="select" bind:value={template}>
				<option value={-1}>Custom follow-up</option>
				{#each suggestions as [name], i}
					<option value={i}>{name}</option>
				{/each}
			</select>
			<span class="text-xs text-surface-600">Nothing is scheduled until you enable this plan.</span>
		</label>
	{/if}
	{#key template}
		<label class="label sm:col-span-2"
			>Name or reason
			<input class="input" name="reason" value={order?.reason ?? suggestion?.[0] ?? ''} required />
		</label>
		<label class="label sm:col-span-2"
			>Required result keys
			<textarea
				class="textarea"
				name="requirements"
				required
				rows="2"
				value={order?.requirements.map((g) => g.join('|')).join(', ') ?? suggestion?.[1] ?? ''}
			></textarea>
			<span class="text-xs text-surface-600"
				>Separate required results with commas and alternatives with |. Example: tsh, alt|alat</span
			>
		</label>
		<label class="label"
			>Due date (optional)
			<input class="input" type="date" name="due" value={order?.due_on ?? ''} />
		</label>
		<label class="label"
			>Repeat after completion (months)
			<input
				class="input"
				type="number"
				min="0"
				max="1200"
				name="months"
				required
				value={order?.cadence_months ?? suggestion?.[2] ?? 0}
			/>
			<span class="text-xs text-surface-600">Use 0 for a one-time order.</span>
		</label>
	{/key}
	{#if !order}
		<label class="label"
			>Accept results from
			<input class="input" type="date" name="start" />
			<span class="text-xs text-surface-600">Defaults to today (UTC).</span>
		</label>
	{/if}
	<label class="flex items-center gap-2 text-sm"
		><input type="checkbox" class="checkbox" name="manual" checked={order?.manual_only ?? false} /> Confirm
		manually only</label
	>
	<label class="label sm:col-span-2"
		>Preparation instructions
		<textarea class="textarea" name="preparation" rows="2" value={order?.preparation ?? ''}
		></textarea>
	</label>
	<button class="btn preset-filled-primary-500 w-fit" type="submit" disabled={busy}
		>{order ? 'Save changes' : 'Enable plan'}</button
	>
</form>
