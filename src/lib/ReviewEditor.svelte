<script lang="ts">
	import { untrack } from 'svelte';
	import { Button, Checkbox, TextInput } from '@smykla-skalski/sui';
	import { formatDate } from '$lib/format';
	import { tr } from '$lib/i18n';
	import RequirementPicker from '$lib/RequirementPicker.svelte';
	import { localDate } from '$lib/supplements';
	import type { TestNames } from '$lib/testOrders';
	import type { TestOrder } from '$lib/types';

	let {
		order,
		busy,
		save,
		names = {},
		suggested = []
	}: {
		order?: TestOrder;
		busy: boolean;
		save: (body: object) => Promise<void>;
		names?: TestNames;
		suggested?: string[];
	} = $props();
	let groups = $state(untrack(() => order?.requirements ?? suggested.map((key) => [key])));
	let picker: ReturnType<typeof RequirementPicker>;
	let failure = $state('');
	let interval = $state(false);
	let days = $state<number | null>(null);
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
		const requirements = picker.commit();
		failure = requirements.length
			? ''
			: tr('Dodaj co najmniej jeden wynik', 'Add at least one result');
		if (failure) return;
		const plan = { requirements, due_on: interval && days ? afterDays(days) : data.get('date') };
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

<form class="grid min-w-0 gap-4" onsubmit={submit}>
	<RequirementPicker
		bind:this={picker}
		label={tr('Wyniki potrzebne do oceny', 'Results needed for the review')}
		bind:groups
		{names}
		error={failure}
	/>
	<div class="grid gap-4 sm:grid-cols-2">
		<label class="field-label"
			><span>{tr('Kiedy ocenić', 'Review timing')}</span>
			<select class="native-field" bind:value={interval}>
				<option value={false}>{tr('W wybranym dniu', 'On a date')}</option>
				<option value={true}>{tr('Po kilku dniach', 'After an interval')}</option>
			</select>
		</label>
		{#if interval}
			<label class="field-label"
				><span>{tr('Za ile dni', 'Days from today')}</span>
				<TextInput type="number" min="1" max="36500" step="1" required bind:value={days} />
				{#if days && days > 0 && days <= 36500 && Number.isInteger(days)}<span
						class="text-sm font-normal"
						>{tr('Termin', 'Due')}
						{formatDate(afterDays(days))}</span
					>{/if}
			</label>
		{:else}
			<label class="field-label"
				><span>{tr('Data oceny', 'Review date')}</span>
				<input
					class="native-field"
					type="date"
					name="date"
					required
					min={order?.requested_on ?? localDate()}
					value={order?.due_on ?? ''}
				/>
			</label>
		{/if}
	</div>
	<Checkbox name="digest" checked={order?.supplement_digest ?? false}
		>{tr(
			'Uwzględnij w przypomnieniu na Telegramie',
			'Include this review in the Telegram reminder'
		)}</Checkbox
	>
	<p class="text-sm text-secondary">
		{tr(
			'Zmiana, przerwa lub odstawienie kończy tę ocenę. Wyniki nigdy nie zmieniają dawkowania.',
			'A change, pause or stop ends this review. Results never change your schedule.'
		)}
	</p>
	<div class="flex justify-end">
		<Button type="submit" loading={busy} tone="signal"
			>{order ? tr('Zapisz ocenę', 'Save review') : tr('Zaplanuj ocenę', 'Schedule review')}</Button
		>
	</div>
</form>
