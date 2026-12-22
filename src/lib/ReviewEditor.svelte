<script lang="ts">
	import { localDate } from '$lib/supplements';
	import { parseRequirements } from '$lib/testOrders';
	import type { TestOrder } from '$lib/types';

	let {
		order,
		busy,
		save,
		suggested = []
	}: {
		order?: TestOrder;
		busy: boolean;
		save: (body: object) => Promise<void>;
		suggested?: string[];
	} = $props();
	let interval = $state(false);
	let days = $state<number>();
	let key: string | undefined;
	let previous: string | undefined;

	function afterDays(n: number) {
		const date = new Date(localDate() + 'T00:00:00Z');
		date.setUTCDate(date.getUTCDate() + n);
		return date.toISOString().slice(0, 10);
	}
	async function submit(event: SubmitEvent & { currentTarget: HTMLFormElement }) {
		event.preventDefault();
		const data = new FormData(event.currentTarget);
		const plan = {
			requirements: parseRequirements(String(data.get('tests'))),
			due_on: interval && days ? afterDays(days) : data.get('date')
		};
		const digest = data.has('digest');
		if (order) {
			await save({ plan, digest });
			return;
		}
		const payload = { ...plan, digest, zone: Intl.DateTimeFormat().resolvedOptions().timeZone };
		const fingerprint = JSON.stringify(payload);
		if (!key || fingerprint !== previous)
			key = crypto.getRandomValues(new Uint32Array(4)).join('-');
		previous = fingerprint;
		await save({ ...payload, request_key: key });
	}
</script>

<form class="mt-3 grid min-w-0 gap-3 text-sm sm:grid-cols-2" onsubmit={submit}>
	<label class="label sm:col-span-2"
		>Required test keys
		<input
			class="input"
			required
			name="tests"
			value={order?.requirements.map((g) => g.join('|')).join(', ') ?? suggested.join(', ')}
		/>
		<span class="text-xs text-surface-600"
			>Separate tests with commas and alternatives with |. Only new, confirmed results can complete
			a review.</span
		>
	</label>
	<label class="label"
		>Review timing
		<select class="select" bind:value={interval}>
			<option value={false}>On a date</option>
			<option value={true}>After an interval</option>
		</select>
	</label>
	{#if interval}
		<label class="label"
			>Days from today
			<input type="number" class="input" min="1" max="36500" step="1" required bind:value={days} />
			{#if days && days > 0 && days <= 36500 && Number.isInteger(days)}<span
					>Due {afterDays(days)}</span
				>{/if}
		</label>
	{:else}
		<label class="label"
			>Review date
			<input
				class="input"
				type="date"
				name="date"
				required
				min={order?.requested_on ?? localDate()}
				value={order?.due_on ?? ''}
			/>
		</label>
	{/if}
	<label class="flex items-start gap-2 sm:col-span-2">
		<input
			class="checkbox"
			type="checkbox"
			name="digest"
			checked={order?.supplement_digest ?? false}
		/>
		Include this review in the generic Telegram count if reminders are enabled in Settings.
	</label>
	<p class="text-xs text-surface-600 sm:col-span-2">
		A change, pause or stop retires this review on its effective date. Results never change your
		schedule.
	</p>
	<button class="btn preset-filled-primary-500 w-fit" type="submit" disabled={busy}
		>{order ? 'Save review' : 'Schedule review'}</button
	>
</form>
