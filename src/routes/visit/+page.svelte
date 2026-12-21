<script lang="ts">
	import { onMount, onDestroy } from 'svelte';
	import { getLocalTimeZone, today } from '@internationalized/date';
	import { api, ApiError } from '$lib/apiClient';
	import { visitSections, selectedSections, type VisitData } from '$lib/visit';
	import license from 'dejavu-fonts-ttf/LICENSE?url';

	let from = $state(''),
		to = $state(''),
		pressure = $state(false);
	let records = $state.raw<VisitData | null>(null);
	let questions = $state(['', '', '']);
	let excluded = $state.raw(new Set<string>());
	let busy = $state(false),
		error = $state(''),
		preview = $state('');
	let disposed = false;
	const sections = $derived(records ? visitSections(records, excluded) : []);
	const selected = $derived(selectedSections(sections, excluded, questions));
	onMount(() => {
		const end = today(getLocalTimeZone());
		from = end.subtract({ days: 30 }).toString();
		to = end.toString();
	});
	onDestroy(() => {
		disposed = true;
		clearPreview();
	});

	function clearPreview() {
		if (preview) URL.revokeObjectURL(preview);
		preview = '';
		error = '';
	}
	function reset() {
		clearPreview();
		records = null;
	}
	function toggle(id: string) {
		clearPreview();
		const next = new Set(excluded);
		if (next.has(id)) next.delete(id);
		else next.add(id);
		excluded = next;
	}
	function readRecords() {
		return api.get<VisitData>('/api/visit-summary', {
			query: { from, to, pressure: String(pressure) }
		});
	}
	async function loadRecords() {
		reset();
		busy = true;
		try {
			records = await readRecords();
		} catch (e) {
			error = e instanceof ApiError ? e.message : 'Could not load visit records.';
		} finally {
			busy = false;
		}
	}

	async function generate() {
		clearPreview();
		busy = true;
		try {
			const fresh = await readRecords();
			if (JSON.stringify(fresh) !== JSON.stringify(records)) {
				records = fresh;
				error = 'Records changed. Review your selection before generating a new PDF.';
				return;
			}
			const { visitPdf, LayoutError } = await import('$lib/visitPdf');
			try {
				const bytes = await visitPdf(from, to, selected);
				if (!disposed)
					preview = URL.createObjectURL(
						new Blob([new Uint8Array(bytes)], { type: 'application/pdf' })
					);
			} catch (e) {
				error = e instanceof LayoutError ? e.message : 'Could not create the local PDF.';
			}
		} catch (e) {
			records = null;
			error =
				e instanceof ApiError ? e.message : 'Could not prepare the preview. Reload the records.';
		} finally {
			busy = false;
		}
	}
</script>

<section class="space-y-5">
	<header>
		<h1 class="page-title">Visit summary</h1>
		<p class="text-sm text-surface-700">
			Choose what to take to your appointment. The one-page PDF is created in this browser.
			Questions stay on this device.
		</p>
	</header>
	<form
		onsubmit={(e) => {
			e.preventDefault();
			void loadRecords();
		}}
	>
		<fieldset
			class="dashboard-panel flex flex-wrap items-end gap-4"
			disabled={busy}
			oninput={reset}
		>
			<label class="label"
				>From<input class="input" type="date" required bind:value={from} max={to} /></label
			>
			<label class="label"
				>To<input class="input" type="date" required bind:value={to} min={from} /></label
			>
			<label class="flex min-h-11 items-center gap-2 text-sm"
				><input type="checkbox" class="checkbox" bind:checked={pressure} />Include blood pressure
				(up to 31 days)</label
			>
			<button class="btn preset-filled-primary-500" type="submit">Load records</button>
		</fieldset>
	</form>
	{#if records}
		<div class="grid items-start gap-5 xl:grid-cols-2">
			<fieldset disabled={busy} class="min-w-0 space-y-4">
				<div class="dashboard-panel space-y-2">
					<h2 class="section-title">Questions for the doctor</h2>
					{#each questions as _, i}
						<input
							class="input"
							aria-label={'Question ' + (i + 1)}
							placeholder={'Question ' + (i + 1) + ' (optional)'}
							bind:value={questions[i]}
							oninput={clearPreview}
							autocomplete="off"
							spellcheck="false"
						/>
					{/each}
				</div>
				<p class="text-sm text-surface-700">
					Only dated treatment events in this period are shown. Open follow-ups include all due
					dates. Changes compare the first and last selected numeric values in the same unit.
				</p>
				{#if !sections.some((s) => s.rows.length)}<p>No records for this selection.</p>{/if}
				{#each sections as section (section.id)}
					{#if section.rows.length}
						<div class="dashboard-panel space-y-3">
							<label class="flex items-center gap-2 font-semibold">
								<input
									type="checkbox"
									class="checkbox"
									checked={!excluded.has(section.id)}
									onchange={() => toggle(section.id)}
								/>
								{section.title}
								{#if section.id !== 'pressure'}
									({selected.find((s) => s.id === section.id)?.rows.length ?? 0}/{section.rows
										.length})
								{/if}
							</label>
							{#if !excluded.has(section.id)}
								<div class="max-h-72 space-y-3 overflow-y-auto">
									{#each section.rows as row (row.id)}
										<label class="flex items-start gap-2 text-sm wrap-anywhere"
											><input
												type="checkbox"
												class="checkbox shrink-0"
												checked={!excluded.has(row.id)}
												onchange={() => toggle(row.id)}
											/>{row.text}</label
										>
									{/each}
								</div>
							{/if}
						</div>
					{/if}
				{/each}
			</fieldset>
			<div class="space-y-3 xl:sticky xl:top-4">
				<div class="flex flex-wrap gap-3">
					<button class="btn preset-filled-primary-500" onclick={generate} disabled={busy}
						>Preview PDF</button
					>
					{#if preview}
						<a class="btn preset-tonal-primary-500" href={preview} download="doctorine-wizyta.pdf"
							>Download PDF</a
						>
						<button onclick={clearPreview} class="btn preset-tonal-surface-500"
							>Close preview</button
						>
					{/if}
				</div>
				{#if error}<p class="text-error-700" role="alert">{error}</p>{/if}
				{#if preview}
					<p class="text-sm text-surface-700">
						Print from the PDF viewer or download the file to print it.
					</p>
					<iframe
						title="Visit PDF preview"
						src={preview}
						class="h-[70vh] w-full rounded-md border border-surface-200"
					></iframe>
				{:else}
					<p class="text-sm text-surface-700">
						Review the PDF before printing. If the selection exceeds A4, remove entries or shorten
						the period.
					</p>
				{/if}
			</div>
		</div>
	{:else if error}
		<p class="text-error-700" role="alert">{error}</p>
	{/if}
	{#if busy}<p role="status">Preparing summary…</p>{/if}
	<a class="text-xs text-surface-600 underline" href={license} download="DejaVu-LICENSE.txt"
		>DejaVu font license</a
	>
</section>

<style>
	@media print {
		section {
			display: none;
		}
	}
</style>
