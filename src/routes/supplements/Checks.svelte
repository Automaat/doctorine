<script lang="ts">
	import { Callout, Disclosure, Link } from '@smykla-skalski/sui';
	import { formatDate } from '$lib/format';
	import { tr } from '$lib/i18n';
	import { amountText, componentName, doseText, quantity, type Day } from '$lib/supplements';
	import {
		binding,
		byIngredient,
		duplicates,
		exceeds,
		limits,
		mineralName,
		scheduled,
		timing,
		type Contribution
	} from './checks';

	let { day }: { day: Day } = $props();
	let population = $state('');
	const groups = $derived(byIngredient(day));
	const mineralLimits = $derived(limits.filter((limit) => groups.has(limit.mineral)));
	const unpaired = $derived(
		!day.levothyroxine.some((tablet) => tablet.offset === 0) &&
			binding.some((key) => groups.has(key))
	);
</script>

{#snippet contribution(entry: Contribution)}
	{const product = $derived(entry.product)}
	{const ingredient = $derived(entry.ingredient)}
	{const listed = $derived(product.components.includes(ingredient))}
	<span class="block"
		><strong>{product.name}</strong>, {listed ? componentName(ingredient) : ''}
		{quantity(ingredient)} ({doseText(product.dose)}{scheduled(entry) && !product.dose.times?.length
			? `, ${tr('bez godziny', 'time unknown')}`
			: ''})</span
	>
{/snippet}

<!--
@component
Safety checks of one day's recorded plans. Every warning says what it means in one sentence and
links its source. No warning never means that the plan is safe, and the words say so.
-->
<section aria-label={tr('Sprawdzenie planu', 'Schedule checks')} class="checks">
	{#each duplicates(groups) as { key, entries } (key)}
		<Callout
			tone="warning"
			title={`${tr('Możliwe powtórzenie', 'Possible duplicate')} · ${mineralName(key) ?? entries[0].ingredient.name}`}
		>
			{tr(
				'Ten sam składnik jest w więcej niż jednym wpisie.',
				'The same ingredient is in more than one entry.'
			)}
			{#each entries as entry}{@render contribution(entry)}{/each}
			<Link href="https://ods.od.nih.gov/factsheets/WYNTK-Consumer/" external
				>{tr('Źródło: NIH, bezpieczeństwo suplementów', 'Source: NIH ODS, supplement safety')},
				{formatDate('2023-01-04')}</Link
			>
		</Callout>
	{/each}

	{#each timing(day, groups) as { entry, tablet, conflict }}
		<Callout
			tone={conflict ? 'warning' : 'quiet'}
			title={`${conflict ? tr('Możliwy konflikt godzin', 'Possible timing conflict') : tr('Godzin nie da się sprawdzić', 'Timing unresolved')} · ${tablet.name || tr('Lewotyroksyna', 'Levothyroxine')}`}
		>
			{tr(
				'Żelazo lub wapń w ciągu czterech godzin od lewotyroksyny może osłabić jej wchłanianie.',
				'Iron or calcium within four hours of oral levothyroxine can reduce its absorption.'
			)}
			{conflict
				? tr(
						'Zapisane godziny dzieli mniej niż cztery godziny.',
						'The recorded local times are less than four hours apart.'
					)
				: ''}
			<span class="block"
				><strong>{tr('Lek', 'Medicine')}</strong>, {formatDate(tablet.date)}, {tablet.uncertain
					? tr('daty leczenia są niepełne lub sprzeczne', 'treatment dates missing or conflicting')
					: tablet.time || tr('godzina nieznana', 'medication time unknown')}</span
			>
			{@render contribution(entry)}
			{#if tablet.name.toLowerCase().trim() === 'synthroid'}
				<Link
					href="https://dailymed.nlm.nih.gov/dailymed/fda/fdaDrugXsl.cfm?setid=1e11ad30-1041-4520-10b0-8f9d30d30fcc"
					external
					>{tr('Źródło', 'Source')}: DailyMed, Synthroid §17, v1537, {formatDate(
						'2024-02-29'
					)}</Link
				>
			{:else}
				<Link
					href="https://dailymed.nlm.nih.gov/dailymed/fda/fdaDrugXsl.cfm?setid=d79526e0-d327-4545-a50c-99678766d817&type=display"
					external
					>{tr('Źródło', 'Source')}: DailyMed, Levothyroxine sodium tablets §17, v108, {formatDate(
						'2026-10-28'
					)}</Link
				>
			{/if}
		</Callout>
	{/each}

	{#if mineralLimits.length}
		<div class="limits">
			<label class="field-label">
				<span
					>{tr('Górna norma USA', 'US upper limit')} · {mineralLimits
						.map(({ mineral }) => mineralName(mineral))
						.join(', ')}</span
				>
				<select class="native-field" bind:value={population}>
					<option value="">{tr('Wybierz, kogo dotyczy', 'Choose who it is for')}</option>
					<option value="adult"
						>{tr(
							'Zdrowa osoba od 19 lat, bez leczenia tymi minerałami',
							'Healthy adult aged 19+ without medical mineral treatment'
						)}</option
					>
					<option value="other">{tr('Inna osoba', 'Other population')}</option>
				</select>
			</label>
			{#if population === 'adult'}
				<p class="text-secondary">
					{tr(
						'Norma dotyczy zwykłego spożycia przez dłuższy czas. Jeden dzień powyżej nie oznacza stałego nadmiaru.',
						'Upper limits apply to usual intake over time. One day above does not establish habitual excess.'
					)}
				</p>
				{#each mineralLimits as limit (limit.mineral)}
					{const total = $derived(day.elemental_mg[limit.mineral])}
					{const averageAbove = $derived(exceeds(total.average, limit.mg))}
					{const dayAbove = $derived(exceeds(total.day, limit.mg))}
					<div class="limit">
						<h4 class="font-semibold">
							{mineralName(limit.mineral)} · {tr(
								`do ${limit.mg} mg dziennie`,
								`up to ${limit.mg} mg/day`
							)}
						</h4>
						<p class={{ 'font-semibold': averageAbove }}>
							{tr('Średnio na dzień', 'Average a day')} · {#if total.average}{amountText(
									total.average
								)} mg, {averageAbove
									? tr('powyżej normy dla stałego spożycia', 'above the habitual limit')
									: tr(
											'bez pełnych danych nie da się ocenić',
											'comparison undetermined'
										)}{:else}{tr('nieznane', 'unknown')}{/if}
						</p>
						<p class={{ 'font-semibold': dayAbove }}>
							{tr('Tego dnia', 'This day')} · {#if total.day}{amountText(total.day)} mg, {dayAbove
									? tr('powyżej dziennej wartości odniesienia', 'above the daily reference')
									: tr(
											'bez pełnych danych nie da się ocenić',
											'comparison undetermined'
										)}{:else}{tr('nieznane', 'unknown')}{/if}
						</p>
						<p class="text-secondary">
							{limit.scope()}
							{#if total.incomplete}
								{tr(
									'To suma częściowa. Pomija brakujące ilości, jednostki j.m. i mL oraz składniki bez zaznaczenia „czysty pierwiastek”.',
									'Partial calculation. Missing amounts, IU, volume and unspecified elemental content are excluded.'
								)}
							{/if}
						</p>
						{#each groups.get(limit.mineral) ?? [] as entry}
							<p class="text-secondary">
								{@render contribution(entry)}
							</p>
						{/each}
						<Link href={limit.url} external
							>{tr('Źródło', 'Source')}: NIH ODS, {limit.source}, {tr('tabela', 'Table')} 3, {formatDate(
								'2026-01-06'
							)}</Link
						>
					</div>
				{/each}
			{:else if population === 'other'}
				<p class="text-secondary">
					{tr('Dla tej osoby nie mamy norm.', 'Upper limits unavailable for this population.')}
				</p>
			{/if}
		</div>
	{/if}

	<p class="text-secondary">
		{tr(
			'Sprawdzamy tylko zapisane plany. Brak ostrzeżenia nie znaczy, że połączenie jest bezpieczne.',
			'Only recorded plans are checked. No warning does not mean a combination is safe.'
		)}
		{#if unpaired}
			{tr(
				'Na ten dzień nie ma zapisanej lewotyroksyny, więc godzin nie porównujemy.',
				'No matching levothyroxine treatment recorded for this date, so hours are not compared.'
			)}
		{/if}
	</p>
	<Disclosure summary={tr('Co sprawdzamy', 'What is checked')}>
		<ul class="notes">
			<li>
				{tr(
					'Powtórzenia: ten sam minerał pod dowolną nazwą albo ta sama nazwa innego składnika w dwóch wpisach.',
					'Duplicates: the same mineral under any name, or another ingredient with the same name, in two entries.'
				)}
			</li>
			<li>
				{tr(
					'Górne normy: tylko magnez i cynk podane jako czysty pierwiastek. Średnia zakłada, że obecne plany się powtarzają.',
					'Upper limits: only elemental zinc and magnesium. Averages assume the current plans repeat.'
				)}
			</li>
			<li>
				{tr(
					'Godziny: wapń i żelazo razem z lewotyroksyną. Polska charakterystyka leku Euthyrox zaleca przyjąć go co najmniej 2 godziny przed nimi. My sprawdzamy ostrożniej, 4 godziny w obie strony, jak w ulotkach z USA. Zmiana czasu się nie liczy.',
					'Timing: calcium and iron with oral levothyroxine. The Polish Euthyrox label says to take it at least 2 hours before them. We check the stricter 4 hours either way, as US labels do. Clock changes are ignored.'
				)}
			</li>
			<li>
				{tr('Lek bierzemy z', 'The medicine comes from')}
				<Link href="/treatments">{tr('historii leczenia', 'treatment history')}</Link>. {tr(
					'Rozpoznajemy lewotyroksynę oraz leki Althyxin, Eferox, Eltroxin, Euthyrox, Letrox, Medithyrox, Novothyral, Synthroid i Tirosint. Zalecenie musi być samą godziną, np. 08:00 lub codziennie 08:00.',
					'Recognized names are levothyroxine, Althyxin, Eferox, Eltroxin, Euthyrox, Letrox, Medithyrox, Novothyral, Synthroid and Tirosint. Instructions must be a daily local time such as 08:00 or Daily 08:00.'
				)}
			</li>
			<li>
				{tr(
					'Magnez, cynk, wapń i żelazo rozpoznajemy po polsku i angielsku, także w solach i w nazwie produktu. Nazw handlowych suplementów nie znamy, więc wpisz ich składniki. Wpisy bez planu są pominięte.',
					'Magnesium, zinc, calcium and iron are recognized in Polish and English, also in salts and in the product name. Supplement brand names are not, so list their ingredients. Entries without a schedule are excluded.'
				)}
			</li>
		</ul>
	</Disclosure>
</section>

<style>
	.checks {
		display: grid;
		gap: var(--sui-space-3);
		margin-block-start: var(--sui-space-4);
		font-size: var(--sui-font-size-control);
	}
	.limits {
		display: grid;
		gap: var(--sui-space-3);
	}
	.limits > .field-label {
		max-inline-size: 28rem;
	}
	.limit {
		display: grid;
		gap: var(--sui-space-1);
		padding-block-start: var(--sui-space-3);
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	.notes {
		display: grid;
		gap: var(--sui-space-2);
		max-inline-size: 65ch;
		padding-inline-start: 1.125rem;
		list-style: disc;
	}
</style>
