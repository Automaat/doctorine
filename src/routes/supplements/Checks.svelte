<script lang="ts">
	import { Link } from '@smykla-skalski/sui';
	import { componentName, doseText, quantity, type Day } from '$lib/supplements';
	import { byIngredient, exceeds, limits, scheduled, timing, type Contribution } from './checks';

	let { day }: { day: Day } = $props();
	let population = $state('');
	const groups = $derived(byIngredient(day));
	const mineralLimits = $derived(limits.filter((limit) => groups.has(limit.name.toLowerCase())));
	const card = 'space-y-1 rounded-md border border-line bg-surface p-3';
</script>

{#snippet source(url: string, label: string)}
	<a class="text-link underline" href={url} rel="noreferrer noopener" target="_blank">{label}</a>
{/snippet}

{#snippet contribution(entry: Contribution)}
	{const product = $derived(entry.product)}
	{const ingredient = $derived(entry.ingredient)}
	<p>
		<strong>{product.name} #{product.supplement_id}</strong> · {componentName(ingredient)}
		· Day {quantity(ingredient)} · Cycle average {quantity({
			amount: ingredient.cycle_average,
			unit: ingredient.unit
		})}/day · {doseText(product.dose)}
		{#if !ingredient.unit}
			· Unit unknown{/if}
		{#if scheduled(entry) && !product.dose.times?.length}
			· Time unknown{/if}
	</p>
{/snippet}

<section aria-label="Schedule checks" class="space-y-3 rounded-md bg-canvas p-3 text-sm">
	<h3 class="font-semibold">Schedule checks · {day.date}</h3>
	<p>
		Limited to recorded plans. Missing entries, other names and actual use are unknown. This cannot
		establish safety.
	</p>

	{#each groups.values() as group}
		{const active = $derived(group.filter(scheduled))}
		{#if active.length > 1}
			<div class={card}>
				<h4 class="font-semibold">Possible duplicate · {active[0].ingredient.name}</h4>
				<p>
					Matching ingredient names in separate records. Each record counts once, even for the same
					product name.
				</p>
				{#each active as entry}
					{@render contribution(entry)}
				{/each}
				{@render source(
					'https://ods.od.nih.gov/factsheets/WYNTK-Consumer/',
					'NIH ODS · Supplement safety · 2023-01-04'
				)}
			</div>
		{/if}
	{/each}

	{#each timing(day, groups) as { entry, tablet, conflict }}
		<div class={card}>
			<h4 class="font-semibold">
				{conflict ? 'Possible timing conflict' : 'Timing unresolved'} · {tablet.name ||
					'Levothyroxine'}
			</h4>
			<p>
				{tablet.date} · {tablet.uncertain
					? 'Treatment dates missing or conflicting'
					: tablet.time || 'Medication time unknown'}
			</p>
			{@render contribution(entry)}
			<p>
				For oral levothyroxine tablets, iron or calcium within four hours can reduce absorption.
				{#if conflict}The recorded local times are less than four hours apart.{/if}
			</p>
			{#if tablet.name.toLowerCase().trim() === 'synthroid'}
				{@render source(
					'https://dailymed.nlm.nih.gov/dailymed/fda/fdaDrugXsl.cfm?setid=1e11ad30-1041-4520-10b0-8f9d30d30fcc',
					'DailyMed · Synthroid §17 · v1537 · 2024-02-29'
				)}
			{:else}
				{@render source(
					'https://dailymed.nlm.nih.gov/dailymed/fda/fdaDrugXsl.cfm?setid=d79526e0-d327-4545-a50c-99678766d817&type=display',
					'DailyMed · Levothyroxine sodium tablets §17 · v108 · 2026-10-28'
				)}
			{/if}
		</div>
	{/each}
	{#if !day.levothyroxine.some((tablet) => tablet.offset === 0)}
		<p>No matching levothyroxine treatment recorded for this date.</p>
	{/if}

	{#if mineralLimits.length}
		<label class="field-label">
			<span>US upper limits · preview only</span>
			<select class="native-field" bind:value={population}>
				<option value="">Population unknown</option>
				<option value="adult">Healthy adult aged 19+ without medical mineral treatment</option>
				<option value="other">Other population</option>
			</select>
		</label>
		{#if population === 'adult'}
			<p>
				Upper limits apply to usual intake over time. One day above the reference does not establish
				habitual excess. Cycle averages assume the current plans repeat.
			</p>
			{#each mineralLimits as limit}
				{const key = $derived(limit.name.toLowerCase())}
				{const total = $derived(day.elemental_mg[key])}
				{const averageAbove = $derived(exceeds(total.average, limit.mg))}
				{const dayAbove = $derived(exceeds(total.day, limit.mg))}
				<div class={card}>
					<h4 class="font-semibold">{limit.name} · {limit.mg} mg/day · US adult upper limit</h4>
					<p>{limit.scope}</p>
					<p>Known elemental amounts from scheduled supplements</p>
					<p class={{ 'font-semibold': averageAbove }}>
						Cycle average · {#if total.average}{total.average} mg/day · {averageAbove
								? 'above habitual limit'
								: 'comparison undetermined'}{:else}Unknown{/if}
					</p>
					<p class={{ 'font-semibold': dayAbove }}>
						Selected day · {#if total.day}{total.day} mg · {dayAbove
								? 'above daily reference'
								: 'comparison undetermined'}{:else}Unknown{/if}
					</p>
					{#if total.incomplete}
						<p>
							Partial calculation. Only known elemental masses count. Missing amounts, IU, volume
							and unspecified elemental content are excluded.
						</p>
					{/if}
					{#each groups.get(key) ?? [] as entry}
						{@render contribution(entry)}
					{/each}
					{@render source(limit.url, 'NIH ODS · ' + limit.name + ' · Table 3 · 2026-01-06')}
				</div>
			{/each}
		{:else}
			<p>Upper limits unavailable for unknown or unsupported populations.</p>
		{/if}
	{/if}
	<details>
		<summary class="cursor-pointer">Rules and missing data</summary>
		<p>
			Duplicate checks use matching ingredient names on this day. Upper limits cover only elemental
			zinc and magnesium. Free-text products and unlisted ingredients are excluded.
		</p>
		<p>
			Timing covers calcium, calcium carbonate, iron and ferrous sulfate with oral levothyroxine
			tablets. In <Link href="/treatments">Treatment history</Link>, recognized names are
			Levothyroxine, Levothyroxine sodium, Levothyroxine sodium tablets and Synthroid. Recorded
			instructions must be a daily local time such as 08:00 or Daily 08:00. Clock changes are
			ignored.
		</p>
	</details>
</section>
