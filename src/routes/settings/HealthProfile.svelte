<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '$lib/apiClient';

	const endpoint = '/api/account/profile';
	const choices = {
		diet: [
			'Diet',
			{
				unrestricted: 'No specific diet',
				vegetarian: 'Vegetarian',
				vegan: 'Vegan',
				pescatarian: 'Pescatarian'
			}
		],
		alcohol: [
			'Alcohol',
			{ abstinent: 'I do not drink', limit: 'I limit alcohol', no_preference: 'No preference' }
		],
		activity: [
			'Usual activity',
			{ sedentary: 'Mostly sitting', light: 'Light', moderate: 'Moderate', intense: 'Intense' }
		],
		mobility: [
			'Movement needs',
			{ unrestricted: 'No restrictions', low_impact: 'Low impact only', seated: 'Seated only' }
		]
	} as const;
	const groups = {
		exclusions: [
			'Foods and drinks to exclude',
			{
				meat: 'Meat',
				fish: 'Fish',
				dairy: 'Dairy',
				eggs: 'Eggs',
				gluten: 'Gluten',
				nuts: 'Nuts',
				caffeine: 'Caffeine'
			}
		],
		goals: [
			'Training goals',
			{
				walking: 'Walking',
				strength: 'Strength',
				endurance: 'Endurance',
				mobility: 'Mobility',
				recovery: 'Recovery'
			}
		],
		devices: [
			'Available devices and equipment',
			{
				step_counter: 'Step counter',
				heart_rate: 'Heart rate monitor',
				sleep_tracker: 'Sleep tracker',
				co2_monitor: 'CO₂ monitor',
				weights: 'Weights',
				bike: 'Bicycle'
			}
		]
	} as const;
	type Group = keyof typeof groups;
	type Profile = Record<keyof typeof choices, string> & Record<Group, string[] | null>;
	type Settings = { id: number; profile: Profile };
	const fields = Object.keys(choices) as (keyof typeof choices)[];
	const lists = Object.keys(groups) as Group[];

	let { userId }: { userId: number } = $props();
	let profile = $state<Profile>();
	let saving = $state(false);
	let message = $state('');

	onMount(async () => {
		try {
			const result = await api.get<Settings>(endpoint);
			if (result.id !== userId) throw new Error();
			profile = result.profile;
		} catch {
			message = 'Cannot load your profile. Reload settings to try again.';
		}
	});

	function pressed(selected: string[] | null, value: string) {
		if (value === 'unknown') return selected === null;
		if (value === 'none') return selected?.length === 0;
		return selected?.includes(value) ?? false;
	}

	function toggle(group: Group, value: string) {
		if (!profile) return;
		message = '';
		const selected = profile[group] ?? [];
		if (value === 'unknown') profile[group] = null;
		else if (value === 'none') profile[group] = [];
		else if (!selected.includes(value)) profile[group] = [...selected, value];
		else {
			const remaining = selected.filter((item) => item !== value);
			profile[group] = remaining.length ? remaining : null;
		}
	}

	async function save(clear = false) {
		if (!profile || saving) return;
		if (
			clear &&
			!window.confirm('Clear all profile preferences? Your medical records will stay unchanged.')
		)
			return;
		saving = true;
		message = '';
		try {
			const result = await api.post<Settings>(endpoint, {
				id: userId,
				profile: clear ? {} : profile
			});
			profile = result.profile;
			message = clear ? 'Profile cleared.' : 'Profile saved.';
		} catch {
			message = 'Could not save your profile. Check your session and try again.';
		} finally {
			saving = false;
		}
	}
</script>

<section class="card space-y-4 p-5">
	<h2 class="h4">Health profile</h2>
	<p class="text-sm text-surface-700">
		These optional preferences describe which habits fit your routine. Leave an answer unspecified
		if you are unsure. Manage <a class="underline" href="/illnesses">conditions</a>,
		<a class="underline" href="/treatments">treatments</a> and
		<a class="underline" href="/history">confirmed history</a> separately.
	</p>
	{#if profile}
		<form
			autocomplete="off"
			onsubmit={(event) => {
				event.preventDefault();
				void save();
			}}
		>
			<fieldset disabled={saving} class="min-w-0 space-y-5" onchange={() => (message = '')}>
				<div class="grid gap-4 sm:grid-cols-2">
					{#each fields as field}
						<label class="label min-w-0">
							<span class="text-sm font-semibold">{choices[field][0]}</span>
							<select class="select w-full" bind:value={profile[field]}>
								<option value="">Not specified</option>
								{#each Object.entries(choices[field][1]) as [value, label]}
									<option {value}>{label}</option>
								{/each}
							</select>
						</label>
					{/each}
				</div>
				{#each lists as group}
					<fieldset class="min-w-0">
						<legend class="text-sm font-semibold">{groups[group][0]}</legend>
						<div class="mt-2 flex flex-wrap gap-2">
							{#each [['unknown', 'Not specified'], ['none', 'None'], ...Object.entries(groups[group][1])] as [value, label]}
								<button
									type="button"
									class="btn min-h-11 border border-surface-300 aria-pressed:border-primary-800 aria-pressed:bg-primary-800 aria-pressed:text-white"
									aria-pressed={pressed(profile[group], value)}
									onclick={() => toggle(group, value)}>{label}</button
								>
							{/each}
						</div>
					</fieldset>
				{/each}
				<div class="flex flex-wrap gap-2">
					<button class="btn preset-filled-primary-500" type="submit"
						>{saving ? 'Saving…' : 'Save profile'}</button
					>
					<button class="btn preset-tonal-error-500" type="button" onclick={() => save(true)}
						>Clear profile</button
					>
				</div>
			</fieldset>
		</form>
	{/if}
	<p class="text-sm" role="status">{message || (profile ? '' : 'Loading profile…')}</p>
</section>
