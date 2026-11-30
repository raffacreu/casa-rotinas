<script lang="ts">
	import { goto } from '$app/navigation';
	import { setup } from '$lib/api/auth';
	import { ApiError } from '$lib/api/client';
	import { session } from '$lib/session.svelte';
	import Alert from '$lib/ui/Alert.svelte';
	import Button from '$lib/ui/Button.svelte';
	import Field from '$lib/ui/Field.svelte';

	let householdName = $state('');
	let displayName = $state('');
	let email = $state('');
	let password = $state('');
	let errorMessage = $state('');
	let fields = $state<Record<string, string>>({});
	let submitting = $state(false);

	async function handleSubmit(event: SubmitEvent) {
		event.preventDefault();
		errorMessage = '';
		fields = {};
		submitting = true;

		try {
			session.set(
				await setup({
					household_name: householdName,
					display_name: displayName,
					email,
					password
				})
			);
			await goto('/');
		} catch (error) {
			if (error instanceof ApiError) {
				errorMessage = error.message;
				fields = error.fields;
			} else {
				errorMessage = 'Não foi possível criar a casa agora. Tente novamente.';
			}
		} finally {
			submitting = false;
		}
	}
</script>

<main class="grid min-h-dvh place-items-center bg-stone-50 px-4 py-10">
	<div class="w-full max-w-md rounded-2xl bg-white p-6 shadow-sm ring-1 ring-stone-200">
		<h1 class="text-xl font-semibold tracking-tight">Primeira configuração</h1>
		<p class="mt-1 text-sm text-stone-500">
			Crie a casa e a sua conta. Depois você convida a outra pessoa em Ajustes.
		</p>

		<form class="mt-6 space-y-4" onsubmit={handleSubmit}>
			<Field
				label="Nome da casa"
				name="household_name"
				bind:value={householdName}
				placeholder="Casa Pedra"
				error={fields.household_name}
			/>
			<Field
				label="Seu nome"
				name="display_name"
				bind:value={displayName}
				autocomplete="name"
				error={fields.display_name}
			/>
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
				autocomplete="new-password"
				hint="Mínimo de 8 caracteres."
				error={fields.password}
			/>

			{#if errorMessage}
				<Alert>{errorMessage}</Alert>
			{/if}

			<Button type="submit" full loading={submitting} disabled={submitting}>
				Criar casa
			</Button>
		</form>
	</div>
</main>