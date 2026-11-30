<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { ApiError } from '$lib/api/client';
	import {
		checkShoppingItem,
		createShoppingItem,
		createShoppingList,
		deleteShoppingItem,
		listShoppingItems,
		listShoppingLists,
		uncheckShoppingItem,
		updateShoppingItem,
		type ShoppingItem,
		type ShoppingItemInput,
		type ShoppingList
	} from '$lib/api/shopping';
	import { formatNumeric, isValidDate } from '$lib/dates';
	import { startPolling } from '$lib/polling';
	import { session } from '$lib/session.svelte';
	import Checklist from '$lib/shopping/Checklist.svelte';
	import ItemDialog from '$lib/shopping/ItemDialog.svelte';
	import Alert from '$lib/ui/Alert.svelte';
	import Button from '$lib/ui/Button.svelte';
	import Dialog from '$lib/ui/Dialog.svelte';
	import Field from '$lib/ui/Field.svelte';

	const archivedMode = $derived(page.url.searchParams.get('status') === 'archived');

	let list = $state<ShoppingList | null>(null);
	let items = $state<ShoppingItem[]>([]);
	let archived = $state<ShoppingList[]>([]);
	let loading = $state(true);
	let error = $state('');
	let toast = $state('');
	let toastTone = $state<'success' | 'error'>('success');
	let busy = $state<string[]>([]);
	let editItem = $state<ShoppingItem | null>(null);

	let createOpen = $state(false);
	let newName = $state('Compras');
	let creating = $state(false);
	let createError = $state('');
	let createFields = $state<Record<string, string>>({});

	let lastMode: boolean | null = null;

	$effect(() => {
		const mode = archivedMode;
		if (mode === lastMode) {
			return;
		}
		lastMode = mode;
		void load();
	});

	$effect(() => {
		if (!toast) {
			return;
		}
		const timer = setTimeout(() => (toast = ''), 4000);
		return () => clearTimeout(timer);
	});

	onMount(() => startPolling(() => load(false)));

	async function load(showSpinner = true) {
		if (showSpinner) {
			loading = true;
		}
		error = '';
		try {
			if (archivedMode) {
				archived = await listShoppingLists('archived');
				list = null;
				items = [];
				return;
			}

			const open = await listShoppingLists('open');
			const current = open[0] ?? null;
			if (!current) {
				list = null;
				items = [];
				return;
			}

			const fresh = await listShoppingItems(current.id);
			list = current;
			items = fresh;
		} catch (failure) {
			const message =
				failure instanceof ApiError ? failure.message : 'Não foi possível carregar as compras.';
			if (list || archived.length > 0) {
				toastTone = 'error';
				toast = message;
			} else {
				error = message;
			}
		} finally {
			if (showSpinner) {
				loading = false;
			}
		}
	}

	async function add(name: string) {
		if (!list) {
			throw new Error('sem lista aberta');
		}
		const created = await createShoppingItem(list.id, { name });
		items = [...items, created];
	}

	function currentMember() {
		const user = session.current?.user;
		return user ? { id: user.id, displayName: user.display_name } : null;
	}

	async function setChecked(item: ShoppingItem, checked: boolean) {
		if (busy.includes(item.id)) {
			return;
		}

		busy = [...busy, item.id];
		const previous = items;
		items = items.map((candidate) =>
			candidate.id === item.id
				? {
						...candidate,
						checked,
						checkedAt: null,
						checkedBy: checked ? currentMember() : null
					}
				: candidate
		);

		try {
			const updated = checked
				? await checkShoppingItem(item.id)
				: await uncheckShoppingItem(item.id);
			items = items.map((candidate) => (candidate.id === updated.id ? updated : candidate));
		} catch {
			items = previous;
			toastTone = 'error';
			toast = checked
				? `Não foi possível marcar “${item.name}”.`
				: `Não foi possível desmarcar “${item.name}”.`;
		} finally {
			busy = busy.filter((id) => id !== item.id);
		}
	}

	async function saveItem(input: ShoppingItemInput) {
		if (!editItem) {
			return;
		}
		const updated = await updateShoppingItem(editItem.id, input);
		items = items.map((candidate) => (candidate.id === updated.id ? updated : candidate));
	}

	async function removeItem() {
		const target = editItem;
		if (!target) {
			return;
		}
		await deleteShoppingItem(target.id);
		items = items.filter((candidate) => candidate.id !== target.id);
	}

	function openCreate() {
		newName = 'Compras';
		createError = '';
		createFields = {};
		createOpen = true;
	}

	async function createList(event: SubmitEvent) {
		event.preventDefault();
		if (creating) {
			return;
		}

		creating = true;
		createError = '';
		createFields = {};
		try {
			const created = await createShoppingList(newName.trim());
			list = created;
			items = [];
			createOpen = false;
			toastTone = 'success';
			toast = 'Lista criada.';
		} catch (failure) {
			if (failure instanceof ApiError) {
				createError = failure.message;
				createFields = failure.fields;
			} else {
				createError = 'Não foi possível criar a lista.';
			}
		} finally {
			creating = false;
		}
	}

	function archivedLabel(entry: ShoppingList): string {
		const stamp = entry.archivedAt ?? entry.createdAt;
		const date = stamp.slice(0, 10);
		return isValidDate(date) ? formatNumeric(date) : '';
	}
</script>

<div class="space-y-6">
	<header class="flex flex-wrap items-start justify-between gap-3">
		<div>
			<h1 class="text-2xl font-semibold tracking-tight">Compras</h1>
			<p class="mt-1 text-sm text-stone-500">
				{archivedMode
					? 'Listas que já foram para casa.'
					: 'A lista compartilhada da casa, aberta nas duas mãos.'}
			</p>
		</div>
		<div class="flex flex-wrap items-center gap-2">
			{#if archivedMode}
				<a
					href="/shopping"
					class="inline-flex min-h-11 items-center rounded-lg bg-white px-4 text-sm font-medium text-stone-700 ring-1 ring-stone-300 hover:bg-stone-50"
				>
					Voltar
				</a>
			{:else}
				<a
					href="/shopping?status=archived"
					class="inline-flex min-h-11 items-center rounded-lg bg-white px-4 text-sm font-medium text-stone-700 ring-1 ring-stone-300 hover:bg-stone-50"
				>
					Arquivadas
				</a>
				<Button variant="secondary" onclick={openCreate}>Nova lista</Button>
			{/if}
		</div>
	</header>

	{#if toast}
		<Alert tone={toastTone}>{toast}</Alert>
	{/if}

	{#if loading}
		<div class="space-y-3" aria-busy="true">
			<div class="h-16 animate-pulse rounded-2xl bg-white ring-1 ring-stone-200"></div>
			<div class="h-16 animate-pulse rounded-2xl bg-white ring-1 ring-stone-200"></div>
			<div class="h-16 animate-pulse rounded-2xl bg-white ring-1 ring-stone-200"></div>
			<span class="sr-only">Carregando compras…</span>
		</div>
	{:else if error}
		<Alert>{error}</Alert>
		<Button variant="secondary" onclick={() => load()}>Tentar de novo</Button>
	{:else if archivedMode}
		{#if archived.length === 0}
			<section class="rounded-2xl bg-white p-6 text-center ring-1 ring-stone-200">
				<p class="text-sm font-medium text-stone-700">Nenhuma lista arquivada.</p>
				<p class="mx-auto mt-1 max-w-sm text-xs leading-relaxed text-stone-500">
					Quando a compra terminar, arquive a lista em “Gerenciar” para guardar o histórico.
				</p>
				<div class="mt-4 flex flex-wrap justify-center gap-2">
					<a
						href="/shopping"
						class="inline-flex min-h-11 items-center rounded-lg bg-white px-4 text-sm font-medium text-stone-700 ring-1 ring-stone-300 hover:bg-stone-50"
					>
						Voltar às compras
					</a>
					<Button onclick={openCreate}>Nova lista</Button>
				</div>
			</section>
		{:else}
			<ul
				class="divide-y divide-stone-100 overflow-hidden rounded-2xl bg-white ring-1 ring-stone-200"
			>
				{#each archived as entry (entry.id)}
					<li>
						<a
							href="/shopping/{entry.id}"
							class="flex min-h-14 items-center justify-between gap-3 px-4 py-3 hover:bg-stone-50"
						>
							<span class="min-w-0 flex-1">
								<span class="block truncate text-sm font-medium text-stone-900">
									{entry.name}
								</span>
								<span class="block text-xs text-stone-500">
									{entry.checkedCount} de {entry.itemCount} · arquivada em {archivedLabel(entry)}
								</span>
							</span>
							<span class="text-lg text-stone-400" aria-hidden="true">›</span>
						</a>
					</li>
				{/each}
			</ul>
		{/if}
	{:else if !list}
		<section class="rounded-2xl bg-white p-6 text-center ring-1 ring-stone-200">
			<p class="text-sm font-medium text-stone-700">Nenhuma lista aberta.</p>
			<p class="mx-auto mt-1 max-w-sm text-xs leading-relaxed text-stone-500">
				Crie a lista da semana para começar a adicionar itens do celular.
			</p>
			<Button onclick={openCreate}>Criar lista</Button>
		</section>
	{:else}
		<div class="flex items-center justify-between gap-3">
			<h2 class="min-w-0 truncate text-base font-semibold text-stone-900">{list.name}</h2>
			<a
				href="/shopping/{list.id}"
				class="inline-flex min-h-11 shrink-0 items-center rounded-lg px-3 text-sm font-medium text-indigo-600 hover:bg-indigo-50"
			>
				Gerenciar
			</a>
		</div>

		<Checklist
			{items}
			busyIds={busy}
			onadd={add}
			oncheck={(item) => setChecked(item, true)}
			onuncheck={(item) => setChecked(item, false)}
			onedit={(item) => (editItem = item)}
		/>
	{/if}
</div>

<Dialog open={createOpen} title="Nova lista" onclose={() => (createOpen = false)}>
	<form class="space-y-4" onsubmit={createList}>
		<Field
			label="Nome da lista"
			name="name"
			bind:value={newName}
			error={createFields.name}
			autocomplete="off"
			required
		/>
		{#if createError}
			<Alert>{createError}</Alert>
		{/if}
		<div class="flex justify-end gap-2">
			<Button variant="ghost" onclick={() => (createOpen = false)}>Cancelar</Button>
			<Button type="submit" loading={creating}>Criar</Button>
		</div>
	</form>
</Dialog>

{#if editItem}
	<ItemDialog
		item={editItem}
		onclose={() => (editItem = null)}
		onsave={saveItem}
		ondelete={removeItem}
	/>
{/if}
