<script lang="ts">
	import {
		Button,
		CheckList,
		ConfirmDialog,
		ErrorState,
		FormError,
		Section,
		Select,
		Skeleton,
		toast
	} from '@smykla-skalski/sui';
	import { onMount } from 'svelte';
	import { api } from '$lib/apiClient';
	import { tr } from '$lib/i18n';

	const endpoint = '/api/account/profile';
	const nothing = 'none';

	type Choice = 'diet' | 'alcohol' | 'activity' | 'mobility';
	type Group = 'exclusions' | 'goals' | 'devices';
	type Option = { value: string; label: string };
	type Question = { label: string; options: Option[] };
	type Profile = Record<Choice, string> & Record<Group, string[] | null>;
	type Settings = { id: number; profile: Profile };

	const choices = $derived<[Choice, Question][]>([
		[
			'diet',
			{
				label: tr('Dieta', 'Diet'),
				options: [
					{ value: 'unrestricted', label: tr('Zwykła', 'No specific diet') },
					{ value: 'vegetarian', label: tr('Wegetariańska', 'Vegetarian') },
					{ value: 'vegan', label: tr('Wegańska', 'Vegan') },
					{ value: 'pescatarian', label: tr('Bez mięsa, z rybami', 'Pescatarian') }
				]
			}
		],
		[
			'alcohol',
			{
				label: tr('Alkohol', 'Alcohol'),
				options: [
					{ value: 'abstinent', label: tr('Nie piję', 'I do not drink') },
					{ value: 'limit', label: tr('Ograniczam alkohol', 'I limit alcohol') },
					{ value: 'no_preference', label: tr('Bez znaczenia', 'No preference') }
				]
			}
		],
		[
			'activity',
			{
				label: tr('Codzienny ruch', 'Usual activity'),
				options: [
					{ value: 'sedentary', label: tr('Głównie siedzę', 'Mostly sitting') },
					{ value: 'light', label: tr('Lekki', 'Light') },
					{ value: 'moderate', label: tr('Umiarkowany', 'Moderate') },
					{ value: 'intense', label: tr('Intensywny', 'Intense') }
				]
			}
		],
		[
			'mobility',
			{
				label: tr('Ograniczenia ruchu', 'Movement needs'),
				options: [
					{ value: 'unrestricted', label: tr('Brak ograniczeń', 'No restrictions') },
					{ value: 'low_impact', label: tr('Bez skoków i biegania', 'Low impact only') },
					{ value: 'seated', label: tr('Tylko na siedząco', 'Seated only') }
				]
			}
		]
	]);
	const groups = $derived<[Group, Question][]>([
		[
			'exclusions',
			{
				label: tr('Czego nie jesz i nie pijesz?', 'What do you avoid eating and drinking?'),
				options: [
					{ value: 'meat', label: tr('Mięso', 'Meat') },
					{ value: 'fish', label: tr('Ryby', 'Fish') },
					{ value: 'dairy', label: tr('Nabiał', 'Dairy') },
					{ value: 'eggs', label: tr('Jajka', 'Eggs') },
					{ value: 'gluten', label: 'Gluten' },
					{ value: 'nuts', label: tr('Orzechy', 'Nuts') },
					{ value: 'caffeine', label: tr('Kofeina', 'Caffeine') },
					{ value: nothing, label: tr('Jem i piję wszystko', 'Nothing to avoid') }
				]
			}
		],
		[
			'goals',
			{
				label: tr('Jakie masz cele treningowe?', 'What are your training goals?'),
				options: [
					{ value: 'walking', label: tr('Spacery', 'Walking') },
					{ value: 'strength', label: tr('Siła', 'Strength') },
					{ value: 'endurance', label: tr('Wytrzymałość', 'Endurance') },
					{ value: 'mobility', label: tr('Mobilność', 'Mobility') },
					{ value: 'recovery', label: tr('Regeneracja', 'Recovery') },
					{ value: nothing, label: tr('Nie mam celów', 'No goals') }
				]
			}
		],
		[
			'devices',
			{
				label: tr('Jaki masz sprzęt?', 'What equipment do you have?'),
				options: [
					{ value: 'step_counter', label: tr('Licznik kroków', 'Step counter') },
					{ value: 'heart_rate', label: tr('Pulsometr', 'Heart rate monitor') },
					{ value: 'sleep_tracker', label: tr('Pomiar snu', 'Sleep tracker') },
					{ value: 'co2_monitor', label: tr('Czujnik CO₂', 'CO₂ monitor') },
					{ value: 'weights', label: tr('Ciężarki', 'Weights') },
					{ value: 'bike', label: tr('Rower', 'Bicycle') },
					{ value: nothing, label: tr('Nie mam sprzętu', 'No equipment') }
				]
			}
		]
	]);

	let { userId }: { userId: number } = $props();
	let profile = $state<Profile>();
	let loading = $state(true);
	let saving = $state(false);
	let clearing = $state(false);
	let error = $state('');

	async function load() {
		loading = true;
		try {
			const result = await api.get<Settings>(endpoint);
			if (result.id === userId) profile = result.profile;
		} catch {
			profile = undefined;
		} finally {
			loading = false;
		}
	}
	onMount(load);

	/** No answer is null and "none of these" is an empty list, which the server keeps apart. */
	const ticked = (saved: string[] | null) => (saved?.length === 0 ? [nothing] : (saved ?? []));

	function answer(group: Group, next: string[]) {
		if (!profile) return;
		const cleared = profile[group]?.length === 0;
		const items = next.filter((value) => value !== nothing);
		if (next.includes(nothing) && !(cleared && items.length)) profile[group] = [];
		else profile[group] = items.length ? items : null;
	}

	async function send(body: Profile | Record<string, never>) {
		const result = await api.post<Settings>(endpoint, { id: userId, profile: body });
		profile = result.profile;
	}

	const failed = () =>
		tr(
			'Nie udało się zapisać profilu. Sprawdź, czy sesja trwa, i spróbuj ponownie.',
			'Could not save your profile. Check your session and try again.'
		);

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (!profile || saving) return;
		saving = true;
		error = '';
		try {
			await send(profile);
			toast({ title: tr('Profil zapisany', 'Profile saved') });
		} catch {
			error = failed();
		} finally {
			saving = false;
		}
	}

	async function clear() {
		error = '';
		await send({});
		toast({ title: tr('Profil wyczyszczony', 'Profile cleared') });
	}
</script>

<Section
	title={tr('Profil zdrowotny', 'Health profile')}
	description={tr(
		'Dopasowuje propozycje nawyków. Możesz pominąć każde pytanie',
		'Fits the habits you are offered. You can skip any question'
	)}
>
	{#if profile}
		<form class="max-w-3xl" autocomplete="off" onsubmit={save} aria-busy={saving}>
			<div class="grid gap-4 pt-1 sm:grid-cols-2">
				{#each choices as [field, question] (field)}
					<label class="field-label"
						><span>{question.label}</span>
						<Select
							disabled={saving}
							options={[{ value: '', label: tr('Bez odpowiedzi', 'Not specified') }].concat(
								question.options
							)}
							bind:value={profile![field]}
						/>
					</label>
				{/each}
			</div>
			<div class="mt-6 grid gap-6">
				{#each groups as [group, question] (group)}
					<CheckList
						label={question.label}
						options={question.options}
						disabled={saving}
						bind:value={() => ticked(profile![group]), (next) => answer(group, next)}
					/>
				{/each}
			</div>
			<div class="mt-6 flex flex-wrap items-center gap-2">
				<Button type="submit" tone="signal" loading={saving}
					>{tr('Zapisz profil', 'Save profile')}</Button
				>
				<Button tone="ghost" disabled={saving} onclick={() => (clearing = true)}
					>{tr('Wyczyść profil', 'Clear profile')}</Button
				>
			</div>
			{#if error}<div class="mt-3"><FormError message={error} /></div>{/if}
		</form>
	{:else if loading}
		<Skeleton rows={4} bars={false} label={tr('Wczytuję profil…', 'Loading profile…')} />
	{:else}
		<ErrorState
			title={tr('Nie udało się wczytać profilu', 'Cannot load your profile')}
			description={tr(
				'Sprawdź, czy sesja trwa, i spróbuj ponownie',
				'Check that you are still signed in and try again'
			)}
			onretry={load}
		/>
	{/if}
</Section>

<ConfirmDialog
	bind:open={clearing}
	title={tr('Wyczyścić profil?', 'Clear your profile?')}
	consequence={tr(
		'Znikną wszystkie odpowiedzi z profilu. Dokumentacja medyczna się nie zmieni.',
		'All profile answers go away. Your medical records stay unchanged.'
	)}
	confirmLabel={tr('Wyczyść odpowiedzi', 'Clear answers')}
	failedLabel={failed}
	tone="stop"
	onconfirm={clear}
/>
