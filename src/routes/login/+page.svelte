<script lang="ts">
	import { fromAction } from 'svelte/attachments';
	import { enhance } from '$app/forms';
	import { Button, Card, Checkbox, Field, FormError } from '@smykla-skalski/sui';
	import { OIDC_LOGIN_PATH } from '$lib/oidc';
	import type { ActionData, PageData } from './$types';

	let { data, form }: { data: PageData; form: ActionData } = $props();
	let submitting = $state(false);
</script>

<main class="flex min-h-dvh items-center justify-center p-4">
	<Card class="w-full max-w-sm">
		<div class="grid gap-5">
			<h1 class="text-xl font-bold">Doctorine</h1>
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
					label="Username"
					name="username"
					autocomplete="username"
					value={form?.username ?? ''}
					required
				/>
				<Field
					label="Password"
					name="password"
					type="password"
					autocomplete="current-password"
					required
				/>
				<Checkbox name="remember_me" label="Remember me" />
				<FormError message={form?.error ?? data.oidcError} />
				<Button type="submit" tone="signal" class="login-action" disabled={submitting}>
					{submitting ? 'Logging in...' : 'Login'}
				</Button>
			</form>
			{#if data.oidcEnabled}
				<Button href={OIDC_LOGIN_PATH} class="login-action" data-sveltekit-reload
					>Sign in with Authelia</Button
				>
			{/if}
		</div></Card
	>
</main>

<style>
	main :global(.login-action) {
		inline-size: 100%;
		max-inline-size: none;
	}
</style>
