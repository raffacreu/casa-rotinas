<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { acceptInvite, previewInvite, type InvitePreview } from '$lib/api/auth';
	import { ApiError } from '$lib/api/client';
	import { session } from '$lib/session.svelte';
	import Alert from '$lib/ui/Alert.svelte';
	import Button from '$lib/ui/Button.svelte';
	import Field from '$lib/ui/Field.svelte';

	const token = page.params.token ?? '';

	let preview = $state<InvitePreview | null>(null);
	let loading = $state(true);
	let loadError = $state('');
	let displayName = $state('');
	let password = $state('');
	let errorMessage = $state('');
	let fields = $state<Record<string, string>>({});
	let submitting = $state(false);

	onMount(async () => {
		try {
			preview = await previewInvite(token);
		} catch (error) {
			loadError =
				error instanceof ApiError ? error.message : 'Não foi possível abrir este convite.';
		} finally {
			loading = false;
		}
	});

	async function handleSubmit(event: SubmitEvent) {
		event.preventDefault();
		errorMessage = '';
		fields = {};
		submitting = true;

		try {
			session.set(await acceptInvite(token, displayName, password));
			await goto('/');
		} catch (error) {
			if (error instanceof ApiError) {
				errorMessage = error.message;
				fields = error.fields;
			} else {
				errorMessage = 'Não foi possível aceitar o convite agora.';
			}
		} finally {
			submitting = false;
		}
	}
</script>

<main class="grid min-h-dvh place-items-center bg-stone-50 px-4 py-10">
	<div class="w-full max-w-md rounded-2xl bg-white p-6 shadow-sm ring-1 ring-stone-200">
		{#if loading}
			<p class="text-sm text-stone-500">Abrindo convite…</p>
		{:else if loadError}
			<h1 class="text-xl font-semibold tracking-tight">Convite indisponível</h1>
			<p class="mt-2 text-sm text-stone-500">{loadError}</p>
			<a
				href="/login"
				class="mt-6 inline-flex min-h-11 items-center rounded-lg bg-indigo-600 px-4 text-sm font-medium text-white hover:bg-indigo-700"
			>
				Ir para o login
			</a>
		{:else if preview}
			<h1 class="text-xl font-semibold tracking-tight">Entrar em {preview.household_name}</h1>
			<p class="mt-1 text-sm text-stone-500">
				{preview.invited_by_name} convidou {preview.email} para esta casa.
			</p>

			<form class="mt-6 space-y-4" onsubmit={handleSubmit}>
				<Field
					label="Seu nome"
					name="display_name"
					bind:value={displayName}
					autocomplete="name"
					error={fields.display_name}
				/>
				<Field
					label="Crie uma senha"
					name="password"
					type="password"
					bind:value={password}
					autocomplete="new-password"
					hint="Mínimo de 8 caracteres."
					error={fields.password}
				/>

				{#if errorMessage}
					<Alert>{errorMessage}</Alert>
				{/if}

				<Button type="submit" full loading={submitting} disabled={submitting}>
					Aceitar convite
				</Button>
			</form>
		{/if}
	</div>
</main>