<script lang="ts">
	import {
		Button,
		Callout,
		ConfirmDialog,
		Disclosure,
		EmptyState,
		FactLine,
		Field,
		IconButton,
		Link,
		Textarea,
		TextInput,
		toast
	} from '@smykla-skalski/sui';
	import { invalidateAll } from '$app/navigation';
	import { page } from '$app/state';
	import { api } from '$lib/apiClient';
	import { formatBytes, formatDate } from '$lib/format';
	import { count, tr } from '$lib/i18n';
	import { serverText } from '$lib/serverText';
	import type { DocumentRecord } from '$lib/types';
	import FormModal from '$lib/ui/FormModal.svelte';
	import Page from '$lib/ui/Page.svelte';
	import { examName, examOption, resultCount } from '../examinations/exam';
	import type { PageData } from './$types';
	import { accepted, fileType, isPdf, readExams } from './file';
	import ReportReview from './ReportReview.svelte';

	const uid = $props.id();

	let { data }: { data: PageData } = $props();
	let adding = $state(page.url.searchParams.has('add'));
	let reviewing = $state<DocumentRecord | null>(null);
	let fresh = $state<number | null>(null);
	let removing = $state<DocumentRecord | null>(null);
	let asking = $state(false);

	const added = $derived(data.documents.find(({ id }) => id === fresh));

	async function upload(form: FormData) {
		if (!String(form.get('document_type') ?? '').trim()) form.set('document_type', 'medical');
		const response = await fetch('/api/documents', { method: 'POST', body: form });
		const body = (await response.json().catch(() => null)) as
			(Partial<DocumentRecord> & { detail?: string }) | null;
		if (!response.ok) {
			throw new Error(
				body?.detail
					? serverText(body.detail)
					: tr('Nie udało się dodać dokumentu', 'The document could not be added')
			);
		}
		await invalidateAll();
		fresh = body?.id && body.content_type && isPdf(body as DocumentRecord) ? body.id : null;
		toast({ title: tr('Dokument dodany', 'Document added') });
	}

	async function remove() {
		if (!removing) return;
		await api.del(`/api/documents/${removing.id}`);
		await invalidateAll();
		toast({ title: tr('Dokument usunięty', 'Document deleted') });
	}

	function review(document: DocumentRecord) {
		fresh = null;
		reviewing = document;
	}
</script>

{#snippet open()}
	<Button tone="signal" onclick={() => (adding = true)}
		>{tr('Dodaj dokument', 'Add document')}</Button
	>
{/snippet}

{#if reviewing}
	<ReportReview
		report={reviewing}
		examinations={data.examinations}
		documents={data.documents}
		close={() => (reviewing = null)}
	/>
{:else}
	<Page
		title={tr('Dokumenty', 'Documents')}
		description={data.documents.length
			? count(
					data.documents.length,
					['dokument', 'dokumenty', 'dokumentów'],
					['document', 'documents']
				)
			: undefined}
		actions={open}
	>
		{#if added}
			<div class="pb-4">
				<Callout live title={tr('Czy to wyniki badań?', 'Are these lab results?')}>
					{tr(
						`Odczytaj wartości z „${added.title}” i dodaj je do swojej historii`,
						`Read the values from “${added.title}” and add them to your history`
					)}
					{#snippet actions()}
						<Button onclick={() => review(added)}>{tr('Odczytaj wyniki', 'Read results')}</Button>
					{/snippet}
				</Callout>
			</div>
		{/if}
		{#if data.documents.length}
			<ul role="list" class="documents">
				{#each data.documents as document (document.id)}
					{const linked = $derived(
						data.examinations.find(({ id }) => id === document.examination_id)
					)}
					<li>
						<div class="about">
							<strong>{document.title}</strong>
							<FactLine class="text-sm text-secondary">
								<span>{fileType(document.content_type)}, {formatBytes(document.size_bytes)}</span>
								<span
									>{document.issued_at
										? `${tr('z', 'dated')} ${formatDate(document.issued_at)}`
										: `${tr('dodano', 'added')} ${formatDate(document.created_at)}`}</span
								>
								{#each readExams(document, data.examinations) as { exam, read } (exam.id)}
									<Link href={`/examinations/${exam.id}`}
										>{resultCount(read)} {tr('z', 'from')} {formatDate(exam.exam_date)}</Link
									>
								{:else}
									{#if linked}
										<Link href={`/examinations/${linked.id}`}>{examName(linked)}</Link>
									{/if}
								{/each}
								{#if document.illness_title}
									<Link href="/illnesses">{document.illness_title}</Link>
								{/if}
							</FactLine>
							{#if document.notes}
								<p class="text-sm whitespace-pre-wrap text-secondary">{document.notes}</p>
							{/if}
						</div>
						<div class="tools">
							{#if isPdf(document)}
								<Button onclick={() => review(document)}
									>{tr('Odczytaj wyniki', 'Read results')}</Button
								>
							{/if}
							<Button
								href={`/api/documents/${document.id}/download`}
								aria-label={`${tr('Pobierz', 'Download')} ${document.title}`}
								tone="ghost">{tr('Pobierz', 'Download')}</Button
							>
							<IconButton
								icon="trash"
								toolbar
								label={`${tr('Usuń', 'Delete')} ${document.title}`}
								onclick={() => {
									removing = document;
									asking = true;
								}}
							/>
						</div>
					</li>
				{/each}
			</ul>
		{:else}
			<EmptyState
				title={tr('Nie ma jeszcze dokumentów', 'No documents yet')}
				description={tr(
					'Dodaj PDF z laboratorium, wypis albo zdjęcie. Pliki zostają na tym serwerze.',
					'Add a lab PDF, a discharge letter or a photo. Files stay on this server.'
				)}
				action={open}
			/>
		{/if}
	</Page>

	<FormModal
		bind:open={adding}
		title={tr('Dodaj dokument', 'Add document')}
		submitLabel={tr('Dodaj', 'Upload')}
		save={upload}
	>
		<div class="grid gap-2">
			<label class="field-label">
				<span>{tr('Plik', 'File')}</span>
				<input
					name="file"
					type="file"
					class="native-field"
					accept={accepted}
					aria-describedby={`${uid}-types`}
					required
				/>
			</label>
			<p id={`${uid}-types`} class="hint">
				{tr('PDF, JPEG, PNG albo WebP do 50 MB', 'PDF, JPEG, PNG or WebP up to 50 MB')}
			</p>
		</div>
		<Field
			label={tr('Nazwa (opcjonalnie)', 'Title (optional)')}
			name="title"
			maxlength={240}
			hint={tr('Bez niej użyjemy nazwy pliku', 'The file name is used without it')}
			autocomplete="off"
		/>
		<Disclosure
			summary={tr('Więcej szczegółów', 'More details')}
			hint={tr('data, powiązania, notatki', 'date, links, notes')}
		>
			<div class="grid gap-4">
				<label class="field-label">
					<span>{tr('Data wystawienia', 'Issued at')}</span>
					<input name="issued_at" type="date" class="native-field" />
				</label>
				<label class="field-label">
					<span>{tr('Badanie', 'Exam')}</span>
					<select name="examination_id" class="native-field">
						<option value="">{tr('Brak', 'None')}</option>
						{#each data.examinations as exam (exam.id)}
							<option value={exam.id}>{examOption(exam)}</option>
						{/each}
					</select>
				</label>
				<label class="field-label">
					<span>{tr('Choroba', 'Condition')}</span>
					<select name="illness_id" class="native-field">
						<option value="">{tr('Brak', 'None')}</option>
						{#each data.illnesses as illness (illness.id)}
							<option value={illness.id}>{illness.title}</option>
						{/each}
					</select>
				</label>
				<label class="field-label">
					<span>{tr('Rodzaj dokumentu', 'Document type')}</span>
					<TextInput
						name="document_type"
						maxlength={80}
						placeholder={tr('Np. wypis ze szpitala', 'For example discharge letter')}
					/>
				</label>
				<label class="field-label">
					<span>{tr('Notatki', 'Notes')}</span>
					<Textarea name="notes" rows={2} />
				</label>
			</div>
		</Disclosure>
	</FormModal>
{/if}

<ConfirmDialog
	bind:open={asking}
	title={tr('Usunąć ten dokument?', 'Delete this document?')}
	consequence={removing
		? tr(
				`„${removing.title}” zniknie na stałe. Odczytane z niego wyniki zostaną`,
				`“${removing.title}” is gone for good. Results read from it stay`
			)
		: ''}
	confirmLabel={tr('Usuń dokument', 'Delete document')}
	tone="stop"
	onconfirm={remove}
/>

<style>
	.documents li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: var(--sui-space-2) var(--sui-space-4);
		padding-block: var(--sui-space-3);
	}
	.documents li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	.about {
		display: grid;
		flex: 1 1 18rem;
		gap: var(--sui-space-1);
		min-inline-size: 0;
	}
	.tools {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--sui-space-2);
	}
	.hint {
		color: var(--sui-text-secondary);
		font-size: var(--sui-font-size-meta);
		line-height: var(--sui-row-copy-leading);
	}
</style>
