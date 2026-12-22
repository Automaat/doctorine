<script lang="ts">
	import { Button, Field, FormError, IconButton, PageHeader, Textarea } from '@smykla-skalski/sui';
	import { invalidateAll } from '$app/navigation';
	import { formatDate } from '$lib/format';
	import { Plus } from 'lucide-svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
	let error = $state('');
	let saving = $state(false);
	let deletingId = $state<number | null>(null);

	const numberFormat = new Intl.NumberFormat('pl-PL', { maximumFractionDigits: 2 });
	const today = new Date().toISOString().slice(0, 10);

	function value(form: FormData, key: string): string {
		return String(form.get(key) ?? '').trim();
	}

	function optionalValue(form: FormData, key: string): string | null {
		const raw = value(form, key);
		return raw === '' ? null : raw;
	}

	async function createWeight(event: SubmitEvent) {
		event.preventDefault();
		error = '';
		saving = true;
		const formEl = event.currentTarget as HTMLFormElement;
		const form = new FormData(formEl);
		const payload = {
			measured_on: value(form, 'measured_on'),
			weight_kg: Number(value(form, 'weight_kg')),
			notes: optionalValue(form, 'notes')
		};
		try {
			const response = await fetch('/api/weights', {
				method: 'POST',
				headers: { 'content-type': 'application/json' },
				body: JSON.stringify(payload)
			});
			if (!response.ok) {
				const body = (await response.json().catch(() => null)) as { detail?: string } | null;
				error = body?.detail ?? 'Save failed';
				return;
			}
			formEl.reset();
			await invalidateAll();
		} catch {
			error = 'Save failed';
		} finally {
			saving = false;
		}
	}

	async function deleteWeight(id: number) {
		error = '';
		deletingId = id;
		try {
			const response = await fetch(`/api/weights/${id}`, { method: 'DELETE' });
			if (!response.ok && response.status !== 204) {
				const body = (await response.json().catch(() => null)) as { detail?: string } | null;
				error = body?.detail ?? 'Delete failed';
				return;
			}
			await invalidateAll();
		} catch {
			error = 'Delete failed';
		} finally {
			deletingId = null;
		}
	}
</script>

<section class="space-y-6">
	<PageHeader title="Weight" description="Log your weight and track the trend over time." />

	<form
		class="grid gap-4 rounded-md border border-line bg-surface p-4 md:grid-cols-3"
		onsubmit={createWeight}
	>
		<label class="field-label">
			<span class="text-sm font-semibold">Date</span>
			<input
				name="measured_on"
				type="date"
				class="native-field"
				value={today}
				max={today}
				required
			/>
		</label>
		<Field
			label="Weight (kg)"
			name="weight_kg"
			type="number"
			min="1"
			max="999"
			step="0.1"
			placeholder="78.5"
			required
		/>
		<label class="field-label md:col-span-3">
			<span class="text-sm font-semibold">Notes</span>
			<Textarea name="notes" rows={2} />
		</label>
		<div class="flex items-center gap-3 md:col-span-3">
			<Button type="submit" disabled={saving} tone="signal">
				{#snippet icon()}<Plus size={18} />{/snippet}
				<span>{saving ? 'Saving...' : 'Add measurement'}</span>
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
					<th>Date</th>
					<th>Weight</th>
					<th>Notes</th>
					<th class="text-right">Actions</th>
				</tr>
			</thead>
			<tbody>
				{#if data.weights.length === 0}
					<tr>
						<td colspan="4" class="text-sm text-secondary">No weight recorded.</td>
					</tr>
				{:else}
					{#each data.weights as entry}
						<tr id={`weight-${entry.id}`} class="scroll-mt-16">
							<td data-label="Date">
								<div class="font-semibold">{formatDate(entry.measured_on)}</div>
							</td>
							<td data-label="Weight">{numberFormat.format(entry.weight_kg)} kg</td>
							<td data-label="Notes">{entry.notes ?? '-'}</td>
							<td data-label="Actions" class="text-right">
								<IconButton
									icon="trash"
									type="button"
									label={`Delete ${formatDate(entry.measured_on)} weight`}
									disabled={deletingId === entry.id}
									onclick={() => deleteWeight(entry.id)}
								/>
							</td>
						</tr>
					{/each}
				{/if}
			</tbody>
		</table>
	</div>
</section>
