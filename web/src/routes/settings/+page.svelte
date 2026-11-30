<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { createInvite, logout, type InviteCreated } from '$lib/api/auth';
	import { ApiError } from '$lib/api/client';
	import { getHousehold, updateHousehold, type HouseholdPayload } from '$lib/api/household';
	import { session } from '$lib/session.svelte';
	import Alert from '$lib/ui/Alert.svelte';
	import Button from '$lib/ui/Button.svelte';
	import Field from '$lib/ui/Field.svelte';

	const TIMEZONES = [
		'America/Sao_Paulo',
		'America/Bahia',
		'America/Manaus',
		'America/Rio_Branco',
		'America/Fortaleza',
		'Europe/Lisbon',
		'Europe/London',
		'UTC'
	];

	let data = $state<HouseholdPayload | null>(null);
	let loadError = $state('');
	let loading = $state(true);

	let name = $state('');
	let timezone = $state('');
	let saving = $state(false);
	let saveMessage = $state('');
	let saveError = $state('');
	let fields = $state<Record<string, string>>({});

	let inviteEmail = $state('');
	let invite = $state<InviteCreated | null>(null);
	let inviteError = $state('');
	let inviting = $state(false);
	let copied = $state(false);

	onMount(async () => {
		try {
			const payload = await getHousehold();
			data = payload;
			name = payload.household.name;
			timezone = payload.household.timezone;
		} catch (error) {
			loadError =
				error instanceof ApiError ? error.message : 'Não foi possível carregar a casa.';
		} finally {
			loading = false;
		}
	});

	async function saveHousehold(event: SubmitEvent) {
		event.preventDefault();
		saveMessage = '';
		saveError = '';
		fields = {};
		saving = true;

		try {
			const updated = await updateHousehold({ name, timezone });
			if (session.current) {
				session.set({ ...session.current, household: updated });
			}
			saveMessage = 'Salvo.';
		} catch (error) {
			if (error instanceof ApiError) {
				saveError = error.message;
				fields = error.fields;
			} else {
				saveError = 'Não foi possível salvar.';
			}
		} finally {
			saving = false;
		}
	}

	async function sendInvite(event: SubmitEvent) {
		event.preventDefault();
		inviteError = '';
		invite = null;
		copied = false;
		inviting = true;

		try {
			invite = await createInvite(inviteEmail);
			inviteEmail = '';
		} catch (error) {
			inviteError = error instanceof ApiError ? error.message : 'Não foi possível criar o convite.';
		} finally {
			inviting = false;
		}
	}

	async function copyLink() {
		if (!invite) return;
		try {
			await navigator.clipboard.writeText(invite.invite_url);
			copied = true;
		} catch {
			copied = false;
		}
	}

	async function signOut() {
		await logout().catch(() => undefined);
		session.clear();
		await goto('/login');
	}
</script>

<div class="space-y-6">
	<header>
		<h1 class="text-2xl font-semibold tracking-tight">Ajustes</h1>
		<p class="mt-1 text-sm text-stone-500">Casa, membros e convite.</p>
	</header>

	{#if loading}
		<p class="text-sm text-stone-500">Carregando…</p>
	{:else if loadError}
		<Alert>{loadError}</Alert>
	{:else if data}
		<section class="rounded-2xl bg-white p-6 ring-1 ring-stone-200">
			<h2 class="text-sm font-semibold text-stone-700">Casa</h2>

			<form class="mt-4 space-y-4" onsubmit={saveHousehold}>
				<Field label="Nome" name="name" bind:value={name} error={fields.name} />
				<label class="block">
					<span class="mb-1.5 block text-sm font-medium text-stone-700">Fuso horário</span>
					<input
						name="timezone"
						bind:value={timezone}
						list="timezones"
						class="min-h-11 w-full rounded-lg border border-stone-300 bg-white px-3 py-2.5 text-sm focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
					/>
					<datalist id="timezones">
						{#each TIMEZONES as tz}
							<option value={tz}></option>
						{/each}
					</datalist>
					{#if fields.timezone}
						<span class="mt-1 block text-xs text-red-600">{fields.timezone}</span>
					{:else}
						<span class="mt-1 block text-xs text-stone-500">
							Usado para decidir o que vence hoje.
						</span>
					{/if}
				</label>

				{#if saveError}
					<Alert>{saveError}</Alert>
				{:else if saveMessage}
					<Alert tone="success">{saveMessage}</Alert>
				{/if}

				<Button type="submit" loading={saving} disabled={saving}>Salvar</Button>
			</form>
		</section>

		<section class="rounded-2xl bg-white p-6 ring-1 ring-stone-200">
			<h2 class="text-sm font-semibold text-stone-700">Membros</h2>
			<ul class="mt-4 divide-y divide-stone-100">
				{#each data.members as member (member.id)}
					<li class="flex items-center justify-between gap-3 py-3">
						<div class="min-w-0">
							<p class="truncate text-sm font-medium text-stone-800">{member.display_name}</p>
							<p class="truncate text-xs text-stone-500">{member.email}</p>
						</div>
						<span
							class="shrink-0 rounded-full bg-stone-100 px-2.5 py-1 text-[11px] font-medium text-stone-600"
						>
							{member.role === 'owner' ? 'dono' : 'membro'}
						</span>
					</li>
				{/each}
			</ul>
		</section>

		<section class="rounded-2xl bg-white p-6 ring-1 ring-stone-200">
			<h2 class="text-sm font-semibold text-stone-700">Convidar pessoa</h2>
			<p class="mt-1 text-xs text-stone-500">
				Gere um link de uso único e envie para a outra pessoa. Expira em 7 dias.
			</p>

			<form class="mt-4 space-y-3" onsubmit={sendInvite}>
				<Field
					label="E-mail"
					name="invite_email"
					type="email"
					bind:value={inviteEmail}
					placeholder="parceiro(a)@example.com"
				/>
				{#if inviteError}
					<Alert>{inviteError}</Alert>
				{/if}
				<Button type="submit" variant="secondary" loading={inviting} disabled={inviting}>
					Gerar convite
				</Button>
			</form>

			{#if invite}
				<div class="mt-4 space-y-2 rounded-lg bg-stone-50 p-3 ring-1 ring-stone-200">
					<p class="break-all font-mono text-xs text-stone-700">{invite.invite_url}</p>
					<Button variant="secondary" onclick={copyLink}>
						{copied ? 'Copiado!' : 'Copiar link'}
					</Button>
				</div>
			{/if}
		</section>

		<section class="rounded-2xl bg-white p-6 ring-1 ring-stone-200">
			<h2 class="text-sm font-semibold text-stone-700">Sessão</h2>
			<p class="mt-1 text-xs text-stone-500">
				Conectado como {session.current?.user.email}.
			</p>
			<div class="mt-4">
				<Button variant="secondary" onclick={signOut}>Sair</Button>
			</div>
		</section>
	{/if}
</div>