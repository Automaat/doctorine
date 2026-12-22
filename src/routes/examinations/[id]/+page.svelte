<script lang="ts">
	import { BackLink, Button, FormError, Link, PageHeader } from '@smykla-skalski/sui';
	import { goto } from '$app/navigation';
	import { formatDate } from '$lib/format';
	import type { ExaminationResult } from '$lib/types';
	import { Trash2 } from 'lucide-svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
	let deleting = $state(false);
	let error = $state('');
	const numberFormat = new Intl.NumberFormat('pl-PL', { maximumFractionDigits: 3 });

	async function removeExamination() {
		if (!window.confirm(`Remove examination "${data.examination.title}"?`)) return;
		error = '';
		deleting = true;
		const response = await fetch(`/api/examinations/${data.examination.id}`, { method: 'DELETE' });
		deleting = false;
		if (!response.ok) {
			const body = (await response.json().catch(() => null)) as { detail?: string } | null;
			error = body?.detail ?? 'Delete failed';
			return;
		}
		await goto('/examinations');
	}

	function resultValue(result: ExaminationResult): string {
		if (result.value_text) return result.value_text;
		if (result.value_numeric === null) return '-';
		return `${result.value_prefix ?? ''}${numberFormat.format(result.value_numeric)}`;
	}

	function resultFlag(result: ExaminationResult): string | null {
		if (result.source_page) return result.flag;
		if (result.flag) return result.flag;
		if (result.value_numeric === null) return null;
		if (result.reference_min !== null && result.value_numeric < result.reference_min) return 'L';
		if (result.reference_max !== null && result.value_numeric > result.reference_max) return 'H';
		if (
			(result.value_prefix === '<' || result.value_prefix === '<=') &&
			result.reference_min !== null &&
			result.value_numeric <= result.reference_min
		) {
			return 'L';
		}
		if (
			(result.value_prefix === '>' || result.value_prefix === '>=') &&
			result.reference_max !== null &&
			result.value_numeric >= result.reference_max
		) {
			return 'H';
		}
		return null;
	}

	function resultRange(result: ExaminationResult): string {
		if (result.source_reference) return result.source_reference;
		if (result.reference_min === null && result.reference_max === null) return '-';
		if (result.reference_min === null)
			return `<= ${numberFormat.format(result.reference_max ?? 0)}`;
		if (result.reference_max === null) return `>= ${numberFormat.format(result.reference_min)}`;
		return `${numberFormat.format(result.reference_min)}-${numberFormat.format(result.reference_max)}`;
	}

	function isBeyondNorm(result: ExaminationResult): boolean {
		return resultFlag(result) !== null;
	}
</script>

<section class="space-y-6">
	<PageHeader title={data.examination.title} description={data.examination.summary ?? undefined}
		>{#snippet kicker()}<BackLink
				href="/examinations"
				label="Back"
			/>{/snippet}{#snippet actions()}<Button
				type="button"
				disabled={deleting}
				onclick={removeExamination}
				tone="stop-quiet"
			>
				{#snippet icon()}<Trash2 size={18} />{/snippet}
				<span>{deleting ? 'Removing...' : 'Remove'}</span>
			</Button>{/snippet}</PageHeader
	>

	{#if error}
		<FormError message={error} />
	{/if}

	<div class="grid gap-4 rounded-md border border-line bg-surface p-4 md:grid-cols-4">
		<div>
			<div class="text-xs font-semibold uppercase text-secondary">Date</div>
			<div>{formatDate(data.examination.exam_date)}</div>
		</div>
		<div>
			<div class="text-xs font-semibold uppercase text-secondary">Status</div>
			<div>{data.examination.result_status}</div>
		</div>
		<div>
			<div class="text-xs font-semibold uppercase text-secondary">Category</div>
			<div>{data.examination.category}</div>
		</div>
		<div>
			<div class="text-xs font-semibold uppercase text-secondary">Facility</div>
			<div>{data.examination.facility ?? '-'}</div>
		</div>
		{#if data.examination.notes}
			<div class="md:col-span-4">
				<div class="text-xs font-semibold uppercase text-secondary">Notes</div>
				<div class="whitespace-pre-wrap">{data.examination.notes}</div>
			</div>
		{/if}
	</div>

	<div class="overflow-x-auto rounded-md border border-line bg-surface">
		<div
			class="grid min-w-[40rem] grid-cols-[minmax(12rem,1fr)_7rem_7rem_9rem_4rem] bg-canvas text-sm font-semibold"
		>
			<div class="px-3 py-2">Result</div>
			<div class="px-3 py-2">Value</div>
			<div class="px-3 py-2">Unit</div>
			<div class="px-3 py-2">Range</div>
			<div class="px-3 py-2">Flag</div>
		</div>
		{#if data.examination.results.length === 0}
			<div class="px-3 py-2 text-sm text-secondary">No structured results.</div>
		{:else}
			{#each data.examination.results as result}
				<div
					class={[
						'grid min-w-[40rem] grid-cols-[minmax(12rem,1fr)_7rem_7rem_9rem_4rem] border-t border-line text-sm',
						isBeyondNorm(result) ? 'result-row-abnormal' : ''
					]}
				>
					<div class="px-3 py-2">
						{result.name}
						{#if result.source_page}
							<div class="text-xs text-secondary">
								{#if result.source_document_id}
									<Link href={`/api/documents/${result.source_document_id}/download`}
										>Original PDF</Link
									>
								{:else}
									Removed PDF {result.source_sha256?.slice(0, 10)}
								{/if}
								· page {result.source_page}
							</div>
						{/if}
					</div>
					<div class="px-3 py-2 font-semibold">{resultValue(result)}</div>
					<div class="px-3 py-2">{result.unit ?? '-'}</div>
					<div class="px-3 py-2">{resultRange(result)}</div>
					<div class="px-3 py-2">
						{#if resultFlag(result)}
							<span class="result-flag-abnormal">{resultFlag(result)}</span>
						{:else}
							-
						{/if}
					</div>
				</div>
			{/each}
		{/if}
	</div>
</section>
