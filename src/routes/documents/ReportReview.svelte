<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api } from '$lib/apiClient';
	import {
		emptyCandidate,
		markerKey,
		parsePage,
		confirmedResults,
		type Candidate
	} from '$lib/report';
	import type { DocumentRecord, Examination } from '$lib/types';

	let {
		report,
		examinations,
		documents,
		close
	}: {
		report: DocumentRecord;
		examinations: Examination[];
		documents: DocumentRecord[];
		close: () => void;
	} = $props();

	let page = $state(1);
	let pages = $state<number | null>(null);
	let image = $state('');
	let examDate = $state('');
	let busy = $state(false);
	let saving = $state(false);
	let note = $state('');
	let pageDate = $state('');
	let error = $state('');
	let rows = $state<Candidate[]>([]);
	const loaded = new Set<number>();
	let selected = $derived(rows.filter((r) => r.confirmed));
	let previous = $derived(
		examinations.filter((e) => e.results.some((r) => r.source_sha256 === report.sha256_hex))
	);
	let repeated = $derived(
		documents.some((d) => d.id !== report.id && d.sha256_hex === report.sha256_hex)
	);
	let tooLarge = $derived(report.size_bytes > 16 * 1024 * 1024);
	const controller = new AbortController();

	onMount(() => {
		if (!tooLarge) void showPage(1);
		return () => controller.abort();
	});

	async function showPage(number: number, ocr = false) {
		if (busy || saving) return;
		busy = true;
		page = number;
		image = '';
		note = '';
		pageDate = '';
		error = '';
		try {
			const preview = await api.get<{
				image: string;
				pages: number;
				text: string;
				warning?: string;
			}>(`/api/documents/${report.id}/preview`, {
				query: { page, ocr: ocr ? 1 : 0 },
				signal: controller.signal
			});
			image = preview.image;
			pages = preview.pages;
			const parsed = parsePage(preview.text, page, ocr);
			if (!examDate && !selected.length) examDate = parsed.date;
			pageDate = parsed.date;
			if (!loaded.has(page) || ocr) {
				const additions = parsed.rows.filter(
					(r) => !rows.some((old) => old.page === page && old.original === r.original)
				);
				rows.push(...additions.slice(0, 300 - rows.length));
				loaded.add(page);
			}
			if (preview.warning) note = preview.warning;
			else if (!parsed.rows.length)
				note = 'No numeric rows recognised. Try local OCR or add results manually.';
		} catch (e) {
			note = e instanceof Error ? e.message : 'Preview unavailable.';
		} finally {
			busy = false;
		}
	}

	function duplicate(row: Candidate) {
		return previous.some(
			(exam) =>
				exam.exam_date === examDate &&
				exam.results.some(
					(result) =>
						result.source_sha256 === report.sha256_hex &&
						result.source_page === row.page &&
						result.test_key === row.key.trim()
				)
		);
	}

	async function save() {
		if (busy || saving || !examDate || !selected.length) return;
		saving = true;
		error = '';
		try {
			const results = confirmedResults(rows);
			const saved = await api.post<Examination>(`/api/documents/${report.id}/confirm`, {
				exam_date: examDate,
				sha256_hex: report.sha256_hex,
				results
			});
			await goto('/examinations/' + saved.id, { invalidateAll: true });
		} catch (e) {
			error = e instanceof Error ? e.message : 'Could not save results.';
		} finally {
			saving = false;
		}
	}
</script>

<section class="space-y-4 rounded-md border border-surface-200 bg-white p-4">
	<header class="flex flex-wrap items-center justify-between gap-3">
		<div>
			<h2 class="text-xl font-semibold">{report.title}</h2>
			<a class="text-sm underline" href={`/api/documents/${report.id}/download`}
				>Download original PDF</a
			>
		</div>
		<button type="button" class="btn preset-tonal-surface-500" disabled={saving} onclick={close}
			>Discard review</button
		>
	</header>
	{#if tooLarge}
		<p>
			Review supports PDFs up to 16 MiB. Enter results in <a class="underline" href="/examinations"
				>Examinations</a
			>.
		</p>
	{:else}
		{#if repeated || previous.length}
			<p class="text-sm font-semibold">
				This PDF {previous.length
					? 'already has imported results.'
					: 'was uploaded more than once.'} Check for duplicates.
			</p>
		{/if}
		<div class="grid items-start gap-5 lg:grid-cols-2">
			<div class="space-y-3 lg:sticky lg:top-4">
				<div class="flex flex-wrap items-center gap-2">
					<button
						class="btn btn-sm preset-tonal-surface-500"
						disabled={busy || saving || page === 1}
						onclick={() => showPage(page - 1)}>Previous</button
					>
					<span>Page {page}{pages ? ' of ' + pages : ''}</span>
					<button
						class="btn btn-sm preset-tonal-surface-500"
						disabled={busy || saving || page >= (pages ?? 100)}
						onclick={() => showPage(page + 1)}>Next</button
					>
					<button
						class="btn btn-sm preset-tonal-primary-500"
						disabled={busy || saving}
						onclick={() => showPage(page, true)}>Run local OCR</button
					>
				</div>
				{#if busy}
					<p role="status">Reading page locally…</p>
				{:else if image}
					<div class="max-h-[75vh] overflow-auto rounded-md border border-surface-200">
						<img
							class="w-full min-w-[48rem]"
							alt={'Original PDF page ' + page}
							src={'data:image/png;base64,' + image}
						/>
					</div>
				{:else}
					<p>Verify the page number against the downloaded original before entering results.</p>
				{/if}
				{#if note}<p role="status" class="text-sm">{note}</p>{/if}
				{#if pageDate && pageDate !== examDate}
					<p role="status" class="text-sm font-semibold">
						This page shows {pageDate}. Save different dates separately.
					</p>
				{/if}
			</div>
			<fieldset class="min-w-0 space-y-4" disabled={busy || saving}>
				<legend class="mb-2 font-semibold">Review numeric results</legend>
				<p class="text-sm">
					Verify every field against the original. Only checked rows from all pages will be saved
					together. Use one examination date per import.
				</p>
				<label class="label"
					>Examination date
					<input
						class="input"
						type="date"
						bind:value={examDate}
						oninput={() => {
							for (const r of rows) r.confirmed = false;
						}}
					/>
				</label>
				{#each rows.filter((r) => r.page === page) as row (row)}
					<div class="space-y-3 rounded-md border border-surface-300 p-3">
						{#if row.original}
							<p class="text-xs break-words text-surface-700">
								{row.uncertain ? 'Uncertain · ' : ''}{row.original}
							</p>
						{/if}
						<div class="grid grid-cols-2 gap-3" oninput={() => (row.confirmed = false)}>
							<label class="label"
								>Analyte<input
									class="input"
									maxlength="200"
									value={row.name}
									oninput={(event) => {
										if (row.key === markerKey(row.name))
											row.key = markerKey(event.currentTarget.value);
										row.name = event.currentTarget.value;
									}}
								/></label
							>
							<label class="label"
								>History key<input class="input" maxlength="120" bind:value={row.key} /></label
							>
							<label class="label"
								>Value (e.g. &lt;0,2)<input
									class="input"
									maxlength="120"
									bind:value={row.value}
								/></label
							>
							<label class="label"
								>Unit<input class="input" maxlength="80" bind:value={row.unit} /></label
							>
							<label class="label col-span-2"
								>Reference range (e.g. 0–5 or &lt;5)<input
									class="input"
									maxlength="120"
									bind:value={row.reference}
								/></label
							>
						</div>
						{#if duplicate(row)}
							<p class="text-sm text-error-700">Already imported from page {page}.</p>
						{:else if examinations.some((exam) => exam.exam_date === examDate && exam.results.some((result) => result.test_key === row.key.trim()))}
							<p class="text-sm">
								This key already has a result on this date. Check for a duplicate.
							</p>
						{/if}
						<div class="flex items-center justify-between gap-2">
							<label class="flex items-center gap-2"
								><input
									type="checkbox"
									class="checkbox"
									disabled={duplicate(row)}
									bind:checked={row.confirmed}
								/>Verified on page {page}</label
							>
							<button
								type="button"
								class="btn btn-sm preset-tonal-error-500"
								onclick={() => (rows = rows.filter((r) => r !== row))}>Reject</button
							>
						</div>
					</div>
				{/each}
				<button
					type="button"
					class="btn preset-tonal-surface-500"
					disabled={rows.length >= 300}
					onclick={() => rows.push(emptyCandidate(page))}>Add manual result</button
				>
				{#if selected.length}
					<p class="text-sm">
						Selected {selected.map((row) => row.key + ' (p. ' + row.page + ')').join(', ')}
					</p>
				{/if}
				{#if error}<p role="alert" class="text-error-700">{error}</p>{/if}
				<button
					type="button"
					class="btn preset-filled-primary-500"
					disabled={!selected.length || !examDate || selected.some(duplicate)}
					onclick={save}>Save verified results ({selected.length})</button
				>
			</fieldset>
		</div>
	{/if}
</section>
