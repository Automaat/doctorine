<script lang="ts">
	import { Button, Chip, FormError, TextInput } from '@smykla-skalski/sui';
	import { tr } from './i18n';
	import { groupLabel, parseRequirements, testKey, type TestNames } from './testOrders';

	const uid = $props.id();

	let {
		label,
		groups = $bindable(),
		names = {},
		error = ''
	}: {
		label: string;
		/** Each group is one required result. Any key inside a group satisfies it. */
		groups: string[][];
		names?: TestNames;
		error?: string;
	} = $props();

	let text = $state('');

	/** Takes what is still typed, so a reader who skips "Dodaj" loses nothing. */
	export function commit() {
		const added = parseRequirements(text)
			.map((group) => group.map((part) => testKey(part, names)).filter(Boolean))
			.filter((group) => group.length);
		const known = new Set(groups.map((group) => group.join('|')));
		groups = [...groups, ...added.filter((group) => !known.has(group.join('|')))];
		text = '';
		return groups;
	}
</script>

<div class="grid gap-2">
	<label class="field-label" for={uid}><span>{label}</span></label>
	{#if groups.length}
		<div class="flex flex-wrap gap-2">
			{#each groups as group (group.join('|'))}
				<Chip
					label={groupLabel(group, names)}
					onremove={() => (groups = groups.filter((other) => other !== group))}
				/>
			{/each}
		</div>
	{/if}
	<div class="flex gap-2">
		<TextInput
			id={uid}
			bind:value={text}
			list={`${uid}-names`}
			autocomplete="off"
			placeholder={tr('Np. TSH albo ferrytyna', 'For example TSH or ferritin')}
			aria-describedby={`${uid}-hint`}
			onkeydown={(event) => {
				if (event.key !== 'Enter' || !text.trim()) return;
				event.preventDefault();
				commit();
			}}
		/>
		<Button type="button" class="flex-none" onclick={() => commit()}>{tr('Dodaj', 'Add')}</Button>
	</div>
	<datalist id={`${uid}-names`}>
		{#each Object.entries(names) as [key, name] (key)}<option value={name}></option>{/each}
	</datalist>
	<p id={`${uid}-hint`} class="text-sm text-secondary">
		{tr(
			'Jeśli wystarczy jeden z kilku wyników, rozdziel je znakiem |',
			'When one of several results is enough, separate them with |'
		)}
	</p>
	{#if error}<FormError message={error} />{/if}
</div>
