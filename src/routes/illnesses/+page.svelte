<script lang="ts">
	import { Button, FormError, PageHeader, TextInput, Textarea } from '@smykla-skalski/sui';
	import { invalidateAll } from '$app/navigation';
	import { formatDate } from '$lib/format';
	import { Plus } from 'lucide-svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
	let error = $state('');
	let saving = $state(false);

	function value(form: FormData, key: string): string | null {
		const raw = String(form.get(key) ?? '').trim();
		return raw === '' ? null : raw;
	}

	async function createIllness(event: SubmitEvent) {
		event.preventDefault();
		error = '';
		saving = true;
		const formEl = event.currentTarget as HTMLFormElement;
		const form = new FormData(formEl);
		const payload = {
			title: value(form, 'title'),
			status: value(form, 'status'),
			diagnosed_on: value(form, 'diagnosed_on'),
			resolved_on: value(form, 'resolved_on'),
			clinician: value(form, 'clinician'),
			notes: value(form, 'notes')
		};
		const response = await fetch('/api/illnesses', {
			method: 'POST',
			headers: { 'content-type': 'application/json' },
			body: JSON.stringify(payload)
		});
		saving = false;
		if (!response.ok) {
			const body = (await response.json().catch(() => null)) as { detail?: string } | null;
			error = body?.detail ?? 'Save failed';
			return;
		}
		formEl.reset();
		await invalidateAll();
	}
</script>

<section class="space-y-6">
	<PageHeader title="Illnesses" description="Track active, monitored, and resolved conditions." />

	<form
		class="grid gap-4 rounded-md border border-line bg-surface p-4 md:grid-cols-2"
		onsubmit={createIllness}
	>
		<label class="field-label">
			<span>Title</span>
			<TextInput name="title" maxlength={200} required />
		</label>
		<label class="field-label">
			<span class="text-sm font-semibold">Status</span>
			<select name="status" class="native-field">
				<option value="active">Active</option>
				<option value="monitoring">Monitoring</option>
				<option value="resolved">Resolved</option>
			</select>
		</label>
		<label class="field-label">
			<span class="text-sm font-semibold">Diagnosed on</span>
			<input name="diagnosed_on" type="date" class="native-field" />
		</label>
		<label class="field-label">
			<span class="text-sm font-semibold">Resolved on</span>
			<input name="resolved_on" type="date" class="native-field" />
		</label>
		<label class="field-label md:col-span-2">
			<span class="text-sm font-semibold">Clinician</span>
			<TextInput name="clinician" maxlength={200} />
		</label>
		<label class="field-label md:col-span-2">
			<span class="text-sm font-semibold">Notes</span>
			<Textarea name="notes" rows={3} />
		</label>
		<div class="flex items-center gap-3 md:col-span-2">
			<Button type="submit" disabled={saving} tone="signal">
				{#snippet icon()}<Plus size={18} />{/snippet}
				<span>{saving ? 'Saving...' : 'Add illness'}</span>
			</Button>
			{#if error}
				<FormError message={error} />
			{/if}
		</div>
	</form>

	<div class="table-cards overflow-hidden rounded-md border border-line bg-surface">
		<table class="data-table">
			<thead>
				<tr>
					<th>Illness</th>
					<th>Status</th>
					<th>Diagnosed</th>
					<th>Clinician</th>
				</tr>
			</thead>
			<tbody>
				{#if data.illnesses.length === 0}
					<tr>
						<td colspan="4" class="text-sm text-secondary">No illnesses recorded.</td>
					</tr>
				{:else}
					{#each data.illnesses as illness}
						<tr>
							<td data-label="Illness">
								<div class="font-semibold">{illness.title}</div>
								{#if illness.notes}
									<div class="text-sm text-secondary">{illness.notes}</div>
								{/if}
							</td>
							<td data-label="Status" class="whitespace-nowrap">{illness.status}</td>
							<td data-label="Diagnosed">{formatDate(illness.diagnosed_on)}</td>
							<td data-label="Clinician">{illness.clinician ?? '-'}</td>
						</tr>
					{/each}
				{/if}
			</tbody>
		</table>
	</div>
</section>
