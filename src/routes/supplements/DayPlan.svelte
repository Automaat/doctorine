<script lang="ts">
	import { Disclosure } from '@smykla-skalski/sui';
	import { tr } from '$lib/i18n';
	import {
		componentName,
		doseText,
		ingredientText,
		isDayOff,
		quantity,
		servingsText,
		type Day
	} from '$lib/supplements';
	import Checks from './Checks.svelte';

	let { day }: { day: Day } = $props();

	const taken = $derived(
		day.products
			.filter(({ dose }) => !isDayOff(dose))
			.toSorted((left, right) =>
				(left.dose.times?.[0] ?? '99:99').localeCompare(right.dose.times?.[0] ?? '99:99')
			)
	);
	const off = $derived(day.products.filter(({ dose }) => isDayOff(dose)));
	const average = (amount: string, unit: Day['totals'][number]['unit']) =>
		quantity({ amount, unit });
</script>

<!--
@component
What to take on one day, by the hour, then what the recorded plans add up to and the safety checks.
-->
{#if taken.length}
	<ol role="list" class="plan">
		{#each taken as entry (entry.supplement_id)}
			<li>
				<span class="time"
					>{entry.dose.times?.length
						? entry.dose.times.join(', ')
						: tr('Bez godziny', 'No time set')}</span
				>
				<span class="name">
					<strong>{entry.name}</strong>
					{#if entry.components.length}<span class="block text-sm text-secondary"
							>{ingredientText(entry.components)}</span
						>{/if}
				</span>
				<span class="dose"
					>{servingsText(entry.dose)}{entry.phase === 'Daily'
						? ''
						: `, ${tr('dzień', 'day')} ${entry.phase}`}</span
				>
			</li>
		{/each}
	</ol>
{:else}
	<p class="text-secondary">
		{tr('Tego dnia nic nie jest zaplanowane.', 'Nothing is planned for this day.')}
	</p>
{/if}
{#if off.length}
	<p class="mt-3 text-sm text-secondary">
		{tr('Dzień przerwy', 'Day off')} · {off.map(({ name }) => name).join(', ')}
	</p>
{/if}

{#if day.products.length}
	{#if day.levothyroxine && day.elemental_mg && day.products.every(({ minerals }) => minerals)}
		<Checks {day} />
	{:else}
		<p class="mt-4 text-sm text-secondary">
			{tr('Sprawdzenie planu jest teraz niedostępne.', 'Schedule checks unavailable.')}
		</p>
	{/if}
{/if}
{#if day.products.length || day.totals.length}
	<div class="mt-2">
		<Disclosure summary={tr('Ile to razem', 'What it adds up to')}>
			<div class="grid gap-4">
				<ul role="list" class="sums">
					{#each day.products as entry (entry.supplement_id)}
						<li>
							<span>{entry.name}, {doseText(entry.dose)}</span>
							<span>{tr('tego dnia', 'this day')} {quantity(entry.product)}</span>
							<span
								>{tr('średnio na dzień', 'average a day')}
								{average(entry.product_cycle_average, entry.product.unit)}</span
							>
						</li>
					{/each}
				</ul>
				{#if day.totals.length}
					<div>
						<h4 class="mb-1 font-semibold">{tr('Składniki czynne', 'Active ingredients')}</h4>
						<ul role="list" class="sums">
							{#each day.totals as total}
								<li>
									<span>{componentName(total)}</span>
									<span>{tr('tego dnia', 'this day')} <strong>{quantity(total)}</strong></span>
									<span
										>{tr('średnio na dzień', 'average a day')}
										{average(total.cycle_average, total.unit)}</span
									>
								</li>
							{/each}
						</ul>
					</div>
				{/if}
				<p class="text-secondary">
					{tr(
						'Liczą się tylko składniki wpisane w planie. Łączymy te same nazwy w zgodnych jednostkach. Średnia obejmuje też dni przerwy.',
						'Only listed ingredients count. Matching names and compatible units are combined. Averages include days off.'
					)}
				</p>
			</div>
		</Disclosure>
	</div>
{/if}

<style>
	.plan li {
		display: grid;
		grid-template-columns: 7rem minmax(0, 1fr) auto;
		align-items: baseline;
		gap: var(--sui-space-1) var(--sui-space-4);
		padding-block: var(--sui-space-3);
		font-variant-numeric: tabular-nums;
	}
	.plan li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	.time {
		color: var(--sui-text-secondary);
	}
	.dose {
		text-align: end;
	}
	.sums {
		font-size: var(--sui-font-size-control);
		font-variant-numeric: tabular-nums;
	}
	.sums li {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 11rem), 1fr));
		gap: 0 var(--sui-space-4);
		padding-block: var(--sui-space-2);
	}
	.sums li + li {
		border-block-start: var(--sui-stroke) solid var(--sui-border-divider);
	}
	@media (max-width: 47.9375rem) {
		.plan li {
			grid-template: 'time dose' 'name name' / minmax(0, 1fr) auto;
		}
		.time {
			grid-area: time;
		}
		.name {
			grid-area: name;
		}
		.dose {
			grid-area: dose;
		}
	}
</style>
