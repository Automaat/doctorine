<script lang="ts">
	import {
		Button,
		Disclosure,
		EmptyState,
		FactLine,
		Pill,
		Section,
		SegmentedControl,
		Textarea,
		TextInput,
		toast
	} from '@smykla-skalski/sui';
	import { invalidateAll } from '$app/navigation';
	import { page } from '$app/state';
	import { api } from '$lib/apiClient';
	import { formatDate, formatRange } from '$lib/format';
	import { tr } from '$lib/i18n';
	import type { Illness } from '$lib/types';
	import FormModal from '$lib/ui/FormModal.svelte';
	import Page from '$lib/ui/Page.svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
	let adding = $state(page.url.searchParams.has('add'));
	let status = $state<string | null>('active');

	const current = $derived(data.illnesses.filter((illness) => illness.status !== 'resolved'));
	const past = $derived(data.illnesses.filter((illness) => illness.status === 'resolved'));

	function statusName(of: Illness['status']): string {
		const names: Record<Illness['status'], string> = {
			active: tr('Aktywna', 'Active'),
			monitoring: tr('Pod obserwacją', 'Monitored'),
			resolved: tr('Zakończona', 'Resolved')
		};
		return names[of];
	}

	function when({ diagnosed_on, resolved_on }: Illness): string {
		if (diagnosed_on && resolved_on) return formatRange(diagnosed_on, resolved_on);
		if (diagnosed_on) return `${tr('od', 'since')} ${formatDate(diagnosed_on)}`;
		if (resolved_on) return `${tr('do', 'until')} ${formatDate(resolved_on)}`;
		return tr('data nieznana', 'date unknown');
	}

	function value(form: FormData, key: string): string | null {
		return String(form.get(key) ?? '').trim() || null;
	}

	async function add(form: FormData) {
		await api.post('/api/illnesses', {
			title: value(form, 'title'),
			status,
			diagnosed_on: value(form, 'diagnosed_on'),
			resolved_on: value(form, 'resolved_on'),
			clinician: value(form, 'clinician'),
			notes: value(form, 'notes')
		});
		await invalidateAll();
		toast({ title: tr('Choroba zapisana', 'Condition saved') });
	}
</script>

{#snippet open()}
	<Button
		tone="signal"
		onclick={() => {
			status = 'active';
			adding = true;
		}}>{tr('Dodaj chorobę', 'Add condition')}</Button
	>
{/snippet}

{#snippet list(items: Illness[])}
	<ul role="list" class="rows">
		{#each items as illness (illness.id)}
			<li>
				<p class="name">
					<strong>{illness.title}</strong>
					{#if illness.status !== 'resolved'}
						<Pill tone={illness.status === 'active' ? 'info' : 'neutral'}
							>{statusName(illness.status)}</Pill
						>
					{/if}
				</p>
				<FactLine class="text-sm text-secondary">
					<span>{when(illness)}</span>
					{#if illness.clinician}<span>{illness.clinician}</span>{/if}
				</FactLine>
				{#if illness.notes}
					<p class="max-w-prose text-sm whitespace-pre-wrap">{illness.notes}</p>
				{/if}
			</li>
		{/each}
	</ul>
{/snippet}

<Page title={tr('Choroby', 'Conditions')} actions={open}>
	{#if !data.illnesses.length}
		<EmptyState
			title={tr('Nie ma zapisanych chorób', 'No conditions yet')}
			description={tr(
				'Dodaj chorobę lub dolegliwość, aby mieć pod ręką daty i lekarza',
				'Add a condition to keep its dates and clinician at hand'
			)}
			action={open}
		/>
	{:else}
		<Section title={tr('Obecne', 'Current')} count={current.length || undefined}>
			{#if current.length}
				{@render list(current)}
			{:else}
				<p class="text-secondary">
					{tr('Wszystkie zapisane choroby są zakończone', 'Every recorded condition is resolved')}
				</p>
			{/if}
		</Section>
		{#if past.length}
			<div class="past">
				<Disclosure summary={tr('Zakończone', 'Resolved')} hint={String(past.length)}>
					{@render list(past)}
				</Disclosure>
			</div>
		{/if}
	{/if}
</Page>

<FormModal
	bind:open={adding}
	title={tr('Dodaj chorobę', 'Add condition')}
	submitLabel={tr('Zapisz chorobę', 'Save condition')}
	save={add}
>
	<label class="field-label">
		<span>{tr('Nazwa', 'Title')}</span>
		<TextInput
			name="title"
			maxlength={200}
			placeholder={tr('Np. niedoczynność tarczycy', 'For example hypothyroidism')}
			autocomplete="off"
			required
		/>
	</label>
	<SegmentedControl
		label={tr('Stan', 'Status')}
		bind:value={status}
		options={[
			{ value: 'active', label: statusName('active') },
			{ value: 'monitoring', label: statusName('monitoring') },
			{ value: 'resolved', label: statusName('resolved') }
		]}
	/>
	<div class="grid gap-4 sm:grid-cols-2">
		<label class="field-label">
			<span>{tr('Data rozpoznania', 'Diagnosed on')}</span>
			<input name="diagnosed_on" type="date" class="native-field" />
		</label>
		{#if status === 'resolved'}
			<label class="field-label">
				<span>{tr('Data zakończenia', 'Resolved on')}</span>
				<input name="resolved_on" type="date" class="native-field" />
			</label>
		{/if}
	</div>
	<Disclosure
		summary={tr('Więcej szczegółów', 'More details')}
		hint={tr('lekarz, notatki', 'clinician, notes')}
	>
		<div class="grid gap-4">
			<label class="field-label">
				<span>{tr('Lekarz lub poradnia', 'Clinician')}</span>
				<TextInput name="clinician" maxlength={200} />
			</label>
			<label class="field-label">
				<span>{tr('Notatki', 'Notes')}</span>
				<Textarea name="notes" rows={3} />
			</label>
		</div>
	</Disclosure>
</FormModal>

<style>
	.rows li {
		display: grid;
		gap: var(--sui-space-1);
		padding-block: var(--sui-space-3);
	}
	.rows li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	.name {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--sui-space-1) var(--sui-space-3);
	}
	.past {
		margin-block-start: var(--sui-rhythm-section-gap);
	}
</style>
