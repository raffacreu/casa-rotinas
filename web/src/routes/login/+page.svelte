<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { login, setupStatus } from '$lib/api/auth';
	import { ApiError } from '$lib/api/client';
	import { session } from '$lib/session.svelte';
	import Alert from '$lib/ui/Alert.svelte';
	import Button from '$lib/ui/Button.svelte';
	import Field from '$lib/ui/Field.svelte';

	let email = $state('');
	let password = $state('');
	let errorMessage = $state('');
	let fields = $state<Record<string, string>>({});
	let submitting = $state(false);

	onMount(async () => {
		const status = await setupStatus().catch(() => ({ needs_setup: false }));
		if (status.needs_setup) {
			await goto('/setup', { replaceState: true });
		}
	});

	async function handleSubmit(event: SubmitEvent) {
		event.preventDefault();
		errorMessage = '';
		fields = {};
		submitting = true;

		try {
			session.set(await login(email, password));
			await goto('/');
		} catch (error) {
			if (error instanceof ApiError) {
				errorMessage = error.message;
				fields = error.fields;
			} else {
				errorMessage = 'Não foi possível entrar agora. Tente novamente.';
			}
		} finally {
			submitting = false;
		}
	}
</script>

<main class="grid min-h-dvh place-items-center bg-stone-50 px-4 py-10">
	<div class="w-full max-w-sm rounded-2xl bg-white p-6 shadow-sm ring-1 ring-stone-200">
		<h1 class="text-xl font-semibold tracking-tight">casa-rotinas</h1>
		<p class="mt-1 text-sm text-stone-500">Entre para ver as rotinas da casa.</p>

		<form class="mt-6 space-y-4" onsubmit={handleSubmit}>
			<Field
				label="E-mail"
				name="email"
				type="email"
				bind:value={email}
				autocomplete="username"
				error={fields.email}
			/>
			<Field
				label="Senha"
				name="password"
				type="password"
				bind:value={password}
				autocomplete="current-password"
				error={fields.password}
			/>

			{#if errorMessage}
				<Alert>{errorMessage}</Alert>
			{/if}

			<Button type="submit" full loading={submitting} disabled={submitting}>Entrar</Button>
		</form>

		<p class="mt-6 text-xs leading-relaxed text-stone-500">
			Esqueceu a senha? Peça para quem administra a casa redefinir em Ajustes, ou rode
			<code class="rounded bg-stone-100 px-1 py-0.5 font-mono text-[11px]">make passwd</code>
			no servidor.
		</p>
	</div>
</main>