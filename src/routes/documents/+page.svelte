<script lang="ts">
	import { Button, Field, FormError, IconButton, PageHeader, Textarea } from '@smykla-skalski/sui';
	import { invalidateAll } from '$app/navigation';
	import { formatBytes, formatDate } from '$lib/format';
	import { Download, Upload } from 'lucide-svelte';
	import ReportReview from './ReportReview.svelte';
	import type { DocumentRecord } from '$lib/types';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
	let error = $state('');
	let uploading = $state(false);
	let deletingId = $state<number | null>(null);
	let reviewing = $state<DocumentRecord | null>(null);

	async function upload(event: SubmitEvent) {
		event.preventDefault();
		error = '';
		uploading = true;
		const form = event.currentTarget as HTMLFormElement;
		const response = await fetch('/api/documents', {
			method: 'POST',
			body: new FormData(form)
		});
		uploading = false;
		if (!response.ok) {
			const body = (await response.json().catch(() => null)) as { detail?: string } | null;
			error = body?.detail ?? 'Upload failed';
			return;
		}
		form.reset();
		await invalidateAll();
	}

	async function removeDocument(id: number) {
		error = '';
		deletingId = id;
		const response = await fetch(`/api/documents/${id}`, { method: 'DELETE' });
		deletingId = null;
		if (!response.ok) {
			const body = (await response.json().catch(() => null)) as { detail?: string } | null;
			error = body?.detail ?? 'Delete failed';
			return;
		}
		await invalidateAll();
	}
</script>

<section class="space-y-6">
	<PageHeader
		title="Documents"
		description="Medical PDFs, scans, lab reports, and discharge files."
	/>

	{#if reviewing}
		<ReportReview
			report={reviewing}
			examinations={data.examinations}
			documents={data.documents}
			close={() => (reviewing = null)}
		/>
	{:else}
		<form
			class="grid gap-4 rounded-md border border-line bg-surface p-4 md:grid-cols-2"
			enctype="multipart/form-data"
			onsubmit={upload}
		>
			<label class="field-label">
				<span class="text-sm font-semibold">File</span>
				<input name="file" type="file" class="native-field" required />
			</label>
			<Field label="Title" name="title" maxlength={240} />
			<Field
				label="Document type"
				name="document_type"
				value="medical"
				defaultValue="medical"
				maxlength={80}
			/>
			<label class="field-label">
				<span class="text-sm font-semibold">Issued at</span>
				<input name="issued_at" type="date" class="native-field" />
			</label>
			<label class="field-label">
				<span class="text-sm font-semibold">Illness</span>
				<select name="illness_id" class="native-field">
					<option value="">None</option>
					{#each data.illnesses as illness}
						<option value={illness.id}>{illness.title}</option>
					{/each}
				</select>
			</label>
			<label class="field-label">
				<span class="text-sm font-semibold">Examination</span>
				<select name="examination_id" class="native-field">
					<option value="">None</option>
					{#each data.examinations as examination}
						<option value={examination.id}>{examination.exam_date} - {examination.title}</option>
					{/each}
				</select>
			</label>
			<label class="field-label md:col-span-2">
				<span class="text-sm font-semibold">Notes</span>
				<Textarea name="notes" rows={3} />
			</label>
			<div class="flex items-center gap-3 md:col-span-2">
				<Button type="submit" disabled={uploading} tone="signal">
					{#snippet icon()}<Upload size={18} />{/snippet}
					<span>{uploading ? 'Uploading...' : 'Upload'}</span>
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
						<th>Title</th>
						<th>Issued</th>
						<th>Linked to</th>
						<th>Size</th>
						<th>Actions</th>
					</tr>
				</thead>
				<tbody>
					{#if data.documents.length === 0}
						<tr>
							<td colspan="5" class="text-sm text-secondary">No documents uploaded.</td>
						</tr>
					{:else}
						{#each data.documents as document}
							<tr>
								<td data-label="Title">
									<div class="font-semibold">{document.title}</div>
									<div class="text-xs text-secondary">{document.original_filename}</div>
								</td>
								<td data-label="Issued">{formatDate(document.issued_at)}</td>
								<td data-label="Linked to">
									{document.illness_title ?? document.examination_title ?? '-'}
								</td>
								<td data-label="Size">{formatBytes(document.size_bytes)}</td>
								<td>
									<div class="flex flex-wrap justify-end gap-2">
										{#if document.content_type === 'application/pdf'}
											<Button type="button" onclick={() => (reviewing = document)}>
												Review results
											</Button>
										{/if}
										<Button
											href={`/api/documents/${document.id}/download`}
											aria-label="Download"
											tone="ghost"
										>
											<Download size={18} />
										</Button>
										<IconButton
											icon="trash"
											type="button"
											label="Delete"
											disabled={deletingId === document.id}
											onclick={() => removeDocument(document.id)}
										/>
									</div>
								</td>
							</tr>
						{/each}
					{/if}
				</tbody>
			</table>
		</div>
	{/if}
</section>
