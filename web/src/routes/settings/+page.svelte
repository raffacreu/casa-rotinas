<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import {
		changePassword,
		createInvite,
		logout,
		resetMemberPassword,
		type InviteCreated
	} from '$lib/api/auth';
	import { ApiError } from '$lib/api/client';
	import {
		getHousehold,
		updateHousehold,
		type HouseholdPayload,
		type Member
	} from '$lib/api/household';
	import { session } from '$lib/session.svelte';
	import Alert from '$lib/ui/Alert.svelte';
	import Button from '$lib/ui/Button.svelte';
	import Dialog from '$lib/ui/Dialog.svelte';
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

	let currentPassword = $state('');
	let newPassword = $state('');
	let confirmPassword = $state('');
	let passwordFields = $state<Record<string, string>>({});
	let passwordError = $state('');
	let passwordMessage = $state('');
	let savingPassword = $state(false);

	let resetTarget = $state<Member | null>(null);
	let resetResult = $state<{ email: string; password: string } | null>(null);
	let resetError = $state('');
	let resetting = $state(false);
	let resetCopied = $state(false);

	const isOwner = $derived(session.current?.role === 'owner');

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

	async function savePassword(event: SubmitEvent) {
		event.preventDefault();
		passwordFields = {};
		passwordError = '';
		passwordMessage = '';

		if (newPassword !== confirmPassword) {
			passwordFields = { confirm: 'as senhas não conferem' };
			return;
		}

		savingPassword = true;
		try {
			await changePassword(currentPassword, newPassword);
			currentPassword = '';
			newPassword = '';
			confirmPassword = '';
			passwordMessage = 'Senha alterada. As outras sessões foram encerradas.';
		} catch (error) {
			if (error instanceof ApiError) {
				passwordFields = error.fields;
				passwordError =
					Object.keys(error.fields).length === 0 ? error.message : '';
			} else {
				passwordError = 'Não foi possível alterar a senha.';
			}
		} finally {
			savingPassword = false;
		}
	}

	function openReset(member: Member) {
		resetTarget = member;
		resetResult = null;
		resetError = '';
		resetCopied = false;
	}

	function closeReset() {
		resetTarget = null;
		resetResult = null;
		resetting = false;
	}

	async function confirmReset() {
		if (!resetTarget) return;
		resetting = true;
		resetError = '';
		try {
			resetResult = await resetMemberPassword(resetTarget.id);
		} catch (error) {
			resetError =
				error instanceof ApiError ? error.message : 'Não foi possível redefinir a senha.';
		} finally {
			resetting = false;
		}
	}

	async function copyGenerated() {
		if (!resetResult) return;
		try {
			await navigator.clipboard.writeText(resetResult.password);
			resetCopied = true;
		} catch {
			resetCopied = false;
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
			<h2 class="text-sm font-semibold text-stone-700">Senha</h2>
			<p class="mt-1 text-xs text-stone-500">
				Trocar a senha encerra as outras sessões desta conta e mantém esta aberta.
			</p>

			<form class="mt-4 space-y-4" onsubmit={savePassword}>
				<Field
					label="Senha atual"
					name="current_password"
					type="password"
					bind:value={currentPassword}
					autocomplete="current-password"
					error={passwordFields.current_password}
				/>
				<Field
					label="Nova senha"
					name="new_password"
					type="password"
					bind:value={newPassword}
					autocomplete="new-password"
					hint="Mínimo de 8 caracteres."
					error={passwordFields.new_password}
				/>
				<Field
					label="Repita a nova senha"
					name="confirm_password"
					type="password"
					bind:value={confirmPassword}
					autocomplete="new-password"
					error={passwordFields.confirm}
				/>

				{#if passwordError}
					<Alert>{passwordError}</Alert>
				{:else if passwordMessage}
					<Alert tone="success">{passwordMessage}</Alert>
				{/if}

				<Button type="submit" loading={savingPassword} disabled={savingPassword}>
					Trocar senha
				</Button>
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
						<div class="flex shrink-0 items-center gap-2">
							{#if isOwner && member.id !== session.current?.user.id}
								<button
									type="button"
									class="inline-flex min-h-11 items-center rounded-lg px-2 text-xs font-medium text-indigo-600 hover:bg-indigo-50"
									onclick={() => openReset(member)}
								>
									Redefinir senha
								</button>
							{/if}
							<span
								class="rounded-full bg-stone-100 px-2.5 py-1 text-[11px] font-medium text-stone-600"
							>
								{member.role === 'owner' ? 'dono' : 'membro'}
							</span>
						</div>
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

<Dialog open={resetTarget !== null} title="Redefinir senha" onclose={closeReset}>
	{#if resetTarget}
		{#if !resetResult}
			<p class="text-sm text-stone-600">
				Uma senha temporária será gerada para <strong>{resetTarget.display_name}</strong>
				({resetTarget.email}). A pessoa será desconectada e precisará entrar com a senha nova.
			</p>

			{#if resetError}
				<Alert>{resetError}</Alert>
			{/if}

			<div class="mt-5 flex justify-end gap-2">
				<Button variant="secondary" onclick={closeReset}>Cancelar</Button>
				<Button loading={resetting} onclick={confirmReset}>Gerar senha</Button>
			</div>
		{:else}
			<p class="text-sm text-stone-600">Senha temporária de {resetResult.email}:</p>
			<p class="mt-2 select-all rounded-lg bg-stone-50 px-3 py-2 text-center font-mono text-base tracking-wider text-stone-800 ring-1 ring-stone-200">
				{resetResult.password}
			</p>
			<p class="mt-2 text-xs text-stone-500">
				Ela aparece uma única vez. Repasse para a pessoa e peça para trocar em Ajustes.
			</p>

			<div class="mt-5 flex justify-end gap-2">
				<Button variant="secondary" onclick={copyGenerated}>
					{resetCopied ? 'Copiado!' : 'Copiar'}
				</Button>
				<Button onclick={closeReset}>Fechar</Button>
			</div>
		{/if}
	{/if}
</Dialog>