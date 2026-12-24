<script lang="ts">
	import {
		Button,
		Checkbox,
		Disclosure,
		Field,
		SegmentedControl,
		TextInput,
		Textarea
	} from '@smykla-skalski/sui';
	import { flushSync, untrack } from 'svelte';
	import { api, ApiError } from '$lib/apiClient';
	import { formatDate } from '$lib/format';
	import { tr } from '$lib/i18n';
	import {
		correctionMinimum,
		localDate,
		units,
		unitText,
		type Component,
		type Evidence,
		type Quantity,
		type Revision
	} from '$lib/supplements';
	import type { Supplement } from '$lib/types';
	import FormModal from '$lib/ui/FormModal.svelte';

	let {
		item,
		action,
		correction = false,
		evidence,
		saved
	}: {
		item?: Supplement;
		action: Revision['action'];
		correction?: boolean;
		evidence: Evidence[];
		/** Runs once the server has stored the entry. */
		saved: () => void | Promise<void>;
	} = $props();
	const latest = untrack(() => item?.history.at(-1));
	const previous = untrack(() => item?.history.findLast((v) => v.plan));
	const plan = previous?.plan;
	const correcting = untrack(() => correction);
	const minimum = untrack(() =>
		correcting && item ? correctionMinimum(item.history) : latest?.effective_on
	);
	const initialDate =
		latest && (correcting || latest.effective_on > localDate()) ? latest.effective_on : localDate();
	const keepAnchor = untrack(() =>
		correcting ? plan?.anchor !== initialDate : action === 'change' || action === 'resume'
	);
	let open = $state(true);
	let more = $state(false);
	let date = $state(initialDate);
	let anchor = $state(keepAnchor ? plan?.anchor : undefined);
	let mode = $state<string | null>('plan');
	let repeat = $state<string | null>(plan?.b ? 'alternate' : 'daily');
	let product = $state<Quantity>(plan ? { ...plan.product } : { amount: '', unit: '' });
	let components = $state<Component[]>(plan?.components?.map((c) => ({ ...c })) ?? []);
	let doses = $state(
		[plan?.a, plan?.b].map((d) => ({
			servings: d?.servings ?? '',
			times: d?.times?.join(', ') ?? ''
		}))
	);
	let selected = $state<number[]>(
		correcting
			? [...(latest?.result_ids ?? [])]
			: keepAnchor
				? [...(previous?.result_ids ?? [])]
				: []
	);
	const active = $derived(action !== 'pause' && action !== 'stop');
	const textOnly = $derived(mode === 'text');
	const alternating = $derived(repeat === 'alternate');

	const title = $derived.by(() => {
		if (!item) return tr('Nowy suplement', 'New supplement');
		if (correcting) return `${tr('Popraw wpis', 'Correct entry')} · ${item.name}`;
		const titles: Record<Revision['action'], string> = {
			start: tr('Ustaw plan', 'Add schedule'),
			change: tr('Zmień plan', 'Change schedule'),
			pause: tr('Zrób przerwę', 'Pause'),
			resume: tr('Wznów', 'Resume'),
			stop: tr('Odstaw', 'Stop'),
			restart: tr('Zacznij ponownie', 'Restart')
		};
		return `${titles[action]} · ${item.name}`;
	});
	const description = $derived.by(() => {
		if (correcting)
			return tr(
				'Poprawka zastępuje ostatni wpis, a stary zostaje w historii',
				'A correction replaces the latest entry and the old one stays in the history'
			);
		if (!active)
			return tr(
				'Plan przestaje obowiązywać od wybranego dnia, a historia zostaje',
				'The schedule ends on the chosen day and the history stays'
			);
		return undefined;
	});

	/** Lets a reader type a decimal comma. The API takes a point. */
	const decimal = (text: string) => text.trim().replace(',', '.');

	function dose(i: number) {
		const { servings, times } = doses[i];
		return {
			servings: decimal(servings),
			times: times.trim() ? times.trim().split(/[,\s]+/) : []
		};
	}

	async function save(form: FormData) {
		const change = {
			action,
			...(correcting ? { correction: true } : {}),
			effective_on: date,
			result_ids: selected,
			plan: active
				? {
						anchor: alternating ? (anchor ?? date) : date,
						purpose: form.get('purpose'),
						product: { ...product, amount: decimal(product.amount) },
						components: components.map((c) => ({ ...c, amount: decimal(c.amount) })),
						a: dose(0),
						b: alternating ? dose(1) : null
					}
				: null
		};
		try {
			if (item) {
				await api.post(`/api/supplements/${item.id}/revisions`, {
					...change,
					revision: latest?.revision ?? 0
				});
			} else {
				await api.post('/api/supplements', {
					name: form.get('name'),
					notes: form.get('notes'),
					...(textOnly
						? { value: form.get('value'), frequency: form.get('frequency') }
						: { start: change })
				});
			}
		} catch (error) {
			if (error instanceof ApiError) throw error;
			throw new Error(
				tr(
					'Nie udało się zapisać. Sprawdź historię, zanim spróbujesz ponownie',
					'Save failed. Check the history before retrying.'
				),
				{ cause: error }
			);
		}
		void saved();
	}

	/** Opens the extra options before the browser moves focus to a field that needs fixing there. */
	function reveal() {
		if (!more) flushSync(() => (more = true));
	}
</script>

{#snippet amount(q: Quantity, label: string, unitLabel: string)}
	<label class="field-label"
		><span>{label}</span>
		<TextInput
			inputmode="decimal"
			pattern={'[0-9]{1,9}([.,][0-9]{1,6})?'}
			placeholder={tr('np. 200', 'e.g. 200')}
			autocomplete="off"
			bind:value={q.amount}
		/>
	</label>
	<label class="field-label"
		><span>{unitLabel}</span>
		<select class="native-field" bind:value={q.unit}
			><option value="">{tr('Nie wiem', 'Unknown')}</option>
			{#each units as unit (unit)}<option value={unit}>{unitText(unit)}</option>{/each}
		</select>
	</label>
{/snippet}

<FormModal
	bind:open
	{title}
	{description}
	submitLabel={item ? tr('Zapisz', 'Save') : tr('Dodaj suplement', 'Add supplement')}
	{save}
>
	{#if !item}
		<Field label={tr('Nazwa', 'Name')} name="name" maxlength={200} autocomplete="off" required />
		<SegmentedControl
			label={tr('Jak zapisać', 'How to record it')}
			bind:value={mode}
			options={[
				{ value: 'plan', label: tr('Z planem', 'With a schedule') },
				{ value: 'text', label: tr('Własnymi słowami', 'In my own words') }
			]}
		/>
	{/if}
	{#if textOnly}
		<div class="grid gap-4 sm:grid-cols-2">
			<Field
				label={tr('Ile', 'Amount')}
				name="value"
				maxlength={120}
				placeholder={tr('np. 200 mg', 'e.g. 200 mg')}
				required
			/>
			<Field
				label={tr('Jak często', 'How often')}
				name="frequency"
				maxlength={120}
				placeholder={tr('np. codziennie wieczorem', 'e.g. every evening')}
				required
			/>
		</div>
	{:else}
		{#if active}
			<SegmentedControl
				label={tr('Jak często', 'How often')}
				bind:value={repeat}
				options={[
					{ value: 'daily', label: tr('Codziennie', 'Every day') },
					{ value: 'alternate', label: tr('Na zmianę A i B', 'Alternating A and B') }
				]}
			/>
			{#each doses.slice(0, alternating ? 2 : 1) as d, i}
				{const day = $derived(`${tr('Dzień', 'Day')} ${i === 0 ? 'A' : 'B'}`)}
				<div class="grid grid-cols-2 gap-4">
					<label class="field-label"
						><span
							>{alternating
								? `${day} · ${tr('porcje', 'servings')}`
								: tr('Porcje dziennie', 'Servings a day')}</span
						><TextInput
							inputmode="decimal"
							placeholder={tr('np. 1', 'e.g. 1')}
							autocomplete="off"
							bind:value={d.servings}
						/></label
					>
					<label class="field-label"
						><span
							>{alternating
								? `${day} · ${tr('godziny', 'times')}`
								: tr('Godziny (opcjonalnie)', 'Times (optional)')}</span
						><TextInput placeholder="08:00, 18:00" autocomplete="off" bind:value={d.times} /></label
					>
				</div>
			{/each}
			<p class="text-sm text-secondary">
				{alternating
					? tr(
							'Wpisz wszystkie porcje z dnia razem. 0 to dzień przerwy.',
							'Enter all servings of a day together. 0 is a day off.'
						)
					: tr(
							'Wpisz wszystkie porcje z dnia razem. Zostaw puste, jeśli nie wiesz.',
							'Enter all servings of a day together. Leave it blank if unknown.'
						)}
			</p>
			<div class="grid grid-cols-2 gap-4">
				{@render amount(
					product,
					tr('Ilość w porcji', 'Amount per serving'),
					tr('Jednostka', 'Unit')
				)}
			</div>
		{/if}
		<div class="grid gap-4 sm:grid-cols-2">
			<label class="field-label"
				><span>{tr('Od kiedy', 'Effective date')}</span><input
					type="date"
					class="native-field"
					required
					min={minimum}
					bind:value={date}
				/></label
			>
			{#if active && alternating}
				<label class="field-label"
					><span>{tr('Pierwszy dzień A', 'First day A')}</span><input
						type="date"
						class="native-field"
						required
						max={date}
						value={anchor ?? date}
						oninput={(e) => (anchor = e.currentTarget.value)}
					/></label
				>
			{/if}
		</div>
	{/if}

	<div oninvalidcapture={reveal}>
		<Disclosure
			summary={tr('Więcej opcji', 'More options')}
			hint={textOnly
				? tr('notatka', 'note')
				: active
					? tr('cel, składniki, wyniki', 'purpose, ingredients, results')
					: tr('wyniki', 'results')}
			bind:open={more}
		>
			<div class="grid gap-5">
				{#if !textOnly && active}
					<Field
						label={tr('Cel', 'Purpose')}
						name="purpose"
						maxlength={1000}
						value={plan?.purpose ?? ''}
						placeholder={tr('np. niska ferrytyna', 'e.g. low ferritin')}
					/>
				{/if}
				{#if !item}
					<label class="field-label"
						><span>{tr('Notatka', 'Notes')}</span><Textarea name="notes" rows={2} /></label
					>
				{/if}
				{#if !textOnly && active}
					<fieldset class="grid gap-3">
						<legend class="mb-2 font-semibold"
							>{tr('Składniki czynne w porcji', 'Active ingredients per serving')}</legend
						>
						<p class="text-sm text-secondary">
							{tr(
								'Składniki służą do sprawdzania powtórzeń, norm i godzin. Wpisz je po angielsku, np. magnesium, zinc, calcium, iron, każdy osobno.',
								'Ingredients are used to check duplicates, limits and times. Add each one separately, including EPA and DHA.'
							)}
						</p>
						{#each components as component, i}
							<div class="ingredient">
								<label class="field-label name"
									><span>{tr('Składnik', 'Ingredient')} {i + 1}</span><TextInput
										maxlength={120}
										autocomplete="off"
										bind:value={component.name}
										required
									/></label
								>
								{@render amount(
									component,
									`${tr('Ilość składnika', 'Ingredient amount')} ${i + 1}`,
									`${tr('Jednostka składnika', 'Ingredient unit')} ${i + 1}`
								)}
								<div class="name flex flex-wrap items-center justify-between gap-2">
									<Checkbox
										bind:checked={component.elemental}
										label={tr('Ilość czystego pierwiastka', 'Elemental amount')}
									/>
									<Button type="button" onclick={() => components.splice(i, 1)} tone="stop-quiet"
										>{tr('Usuń składnik', 'Remove ingredient')}</Button
									>
								</div>
							</div>
						{/each}
						{#if components.length}
							<p class="text-sm text-secondary">
								{tr(
									'Zaznacz czysty pierwiastek tylko wtedy, gdy tak podaje etykieta.',
									'Mark elemental amounts only when the label says so.'
								)}
							</p>
						{/if}
						<div>
							<Button
								type="button"
								disabled={components.length >= 50}
								onclick={() =>
									components.push({ name: '', elemental: false, amount: '', unit: '' })}
								>{tr('Dodaj składnik', 'Add ingredient')}</Button
							>
						</div>
					</fieldset>
				{/if}
				{#if !textOnly}
					{#if evidence.length}
						<fieldset>
							<legend class="mb-2 font-semibold"
								>{tr('Powiązane wyniki badań', 'Linked results')}{selected.length
									? ` (${selected.length})`
									: ''}</legend
							>
							<div class="results">
								{#each evidence as result (result.id)}
									<label class="flex items-start gap-2 text-sm"
										><input
											type="checkbox"
											class="group-check mt-0.5"
											value={result.id}
											bind:group={selected}
										/>
										{result.name}, {formatDate(result.exam_date)}</label
									>
								{/each}
							</div>
						</fieldset>
					{:else}
						<p class="text-sm text-secondary">
							{tr(
								'Nie ma potwierdzonych wyników do powiązania.',
								'No confirmed results available to link.'
							)}
						</p>
					{/if}
				{/if}
			</div>
		</Disclosure>
	</div>
</FormModal>

<style>
	.ingredient {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: var(--sui-space-3);
		padding-block-end: var(--sui-space-4);
		border-block-end: var(--sui-stroke) solid var(--sui-border-divider);
	}
	.ingredient > .name {
		grid-column: 1 / -1;
	}
	.results {
		display: grid;
		gap: var(--sui-space-2);
		max-block-size: 14rem;
		overflow: auto;
	}
</style>
