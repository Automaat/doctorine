<script lang="ts">
	import { fromAction } from 'svelte/attachments';
	import { enhance } from '$app/forms';
	import { Button, Checkbox, Field, FormError, SegmentedControl } from '@smykla-skalski/sui';
	import { chooseLocale, locale, parseLocale, tr } from '$lib/i18n';
	import { OIDC_LOGIN_PATH, oidcErrorMessage } from '$lib/oidc';
	import type { ActionData, PageData } from './$types';

	let { data, form }: { data: PageData; form: ActionData } = $props();
	let submitting = $state(false);
	let rememberMe = $state(false);

	const problem = $derived.by(() => {
		if (!form?.error) return oidcErrorMessage(data.oidcError);
		if (form.error === 'missing')
			return tr('Podaj nazwę użytkownika i hasło', 'Enter your username and password');
		if (form.error === 'invalid')
			return tr('Nieprawidłowa nazwa użytkownika lub hasło', 'Invalid username or password');
		return tr(
			'Logowanie teraz nie działa. Spróbuj ponownie za chwilę',
			'Sign-in is unavailable right now. Try again in a moment'
		);
	});
</script>

<svelte:head><title>{tr('Logowanie', 'Sign in')} · Doctorine</title></svelte:head>

<main>
	<div class="box">
		<header>
			<img src="/icon.svg" alt="" width="64" height="64" />
			<h1>Doctorine</h1>
			<p class="text-secondary">
				{tr('Twoja prywatna dokumentacja zdrowotna', 'Your private health record')}
			</p>
		</header>
		<form
			method="POST"
			class="grid gap-4"
			{@attach fromAction(enhance, () => () => {
				submitting = true;
				return async ({ update }) => {
					await update();
					submitting = false;
				};
			})}
		>
			<Field
				label={tr('Nazwa użytkownika', 'Username')}
				name="username"
				autocomplete="username"
				autocapitalize="none"
				value={form?.username ?? ''}
				required
				requiredLabel=""
			/>
			<Field
				label={tr('Hasło', 'Password')}
				name="password"
				type="password"
				autocomplete="current-password"
				required
				requiredLabel=""
			/>
			<Checkbox
				class="-ms-2"
				name="remember_me"
				bind:checked={rememberMe}
				label={tr('Zapamiętaj mnie na 30 dni', 'Remember me for 30 days')}
				description={tr('Tylko na prywatnym urządzeniu.', 'Use only on a private device.')}
			/>
			<FormError message={problem} />
			<Button type="submit" tone="signal" class="login-action" loading={submitting}
				>{tr('Zaloguj się', 'Sign in')}</Button
			>
		</form>
		{#if data.oidcEnabled}
			<form method="POST" action={OIDC_LOGIN_PATH} data-sveltekit-reload class="-mt-4">
				{#if rememberMe}<input type="hidden" name="remember_me" value="on" />{/if}
				<Button type="submit" class="login-action"
					>{tr('Zaloguj się przez Authelia', 'Sign in with Authelia')}</Button
				>
			</form>
		{/if}
		<SegmentedControl
			class="language"
			label={tr('Język', 'Language')}
			hideLabel
			options={[
				{ value: 'pl', label: 'Polski' },
				{ value: 'en', label: 'English' }
			]}
			bind:value={() => locale(), (next) => chooseLocale(parseLocale(next))}
		/>
	</div>
</main>

<style>
	main {
		display: grid;
		min-block-size: 100dvh;
		place-items: center;
		padding: var(--sui-space-6) var(--sui-space-5);
	}
	.box {
		display: grid;
		gap: var(--sui-space-8);
		inline-size: 100%;
		max-inline-size: 22rem;
	}
	header {
		display: grid;
		justify-items: center;
		text-align: center;
	}
	h1 {
		margin-block: var(--sui-space-4) var(--sui-space-1);
		font-size: 1.75rem;
		font-weight: 700;
		line-height: 2.25rem;
		letter-spacing: -0.02em;
	}
	main :global(.login-action) {
		inline-size: 100%;
		max-inline-size: none;
	}
	main :global(.language) {
		justify-self: center;
	}
</style>
