<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { ApiError } from '$lib/api/client';
	import {
		checkShoppingItem,
		checkoutShoppingList,
		clearCheckedItems,
		createShoppingItem,
		deleteShoppingItem,
		deleteShoppingList,
		getShoppingList,
		listShoppingItems,
		uncheckShoppingItem,
		updateShoppingItem,
		updateShoppingList,
		type ShoppingItem,
		type ShoppingItemInput,
		type ShoppingList
	} from '$lib/api/shopping';
	import { startPolling } from '$lib/polling';
	import { session } from '$lib/session.svelte';
	import Checklist from '$lib/shopping/Checklist.svelte';
	import ItemDialog from '$lib/shopping/ItemDialog.svelte';
	import Alert from '$lib/ui/Alert.svelte';
	import Button from '$lib/ui/Button.svelte';
	import Dialog from '$lib/ui/Dialog.svelte';
	import Field from '$lib/ui/Field.svelte';

	const listId = $derived(page.params.id ?? '');

	let list = $state<ShoppingList | null>(null);
	let items = $state<ShoppingItem[]>([]);
	let loading = $state(true);
	let error = $state('');
	let toast = $state('');
	let toastTone = $state<'success' | 'error'>('success');
	let busy = $state<string[]>([]);
	let editItem = $state<ShoppingItem | null>(null);

	let renameOpen = $state(false);
	let renameName = $state('');
	let renameBusy = $state(false);
	let renameError = $state('');
	let renameFields = $state<Record<string, string>>({});

	let clearOpen = $state(false);
	let clearBusy = $state(false);
	let clearError = $state('');

	let checkoutBusy = $state(false);

	let deleteOpen = $state(false);
	let deleteBusy = $state(false);
	let deleteError = $state('');

	let archiveBusy = $state(false);

	let loadedId = '';

	$effect(() => {
		const id = listId;
		if (id === loadedId) {
			return;
		}
		loadedId = id;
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

	const checkedCount = $derived(items.filter((item) => item.checked).length);

	async function load(showSpinner = true) {
		if (showSpinner) {
			loading = true;
		}
		error = '';
		try {
			const [freshList, freshItems] = await Promise.all([
				getShoppingList(listId),
				listShoppingItems(listId)
			]);
			list = freshList;
			items = freshItems;
		} catch (failure) {
			const message =
				failure instanceof ApiError ? failure.message : 'Não foi possível carregar a lista.';
			if (list) {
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
			throw new Error('lista não carregada');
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

	function openRename() {
		if (!list) {
			return;
		}
		renameName = list.name;
		renameError = '';
		renameFields = {};
		renameOpen = true;
	}

	async function rename(event: SubmitEvent) {
		event.preventDefault();
		if (!list || renameBusy) {
			return;
		}

		renameBusy = true;
		renameError = '';
		renameFields = {};
		try {
			list = await updateShoppingList(list.id, { name: renameName.trim() });
			renameOpen = false;
			toastTone = 'success';
			toast = 'Lista renomeada.';
		} catch (failure) {
			if (failure instanceof ApiError) {
				renameError = failure.message;
				renameFields = failure.fields;
			} else {
				renameError = 'Não foi possível renomear a lista.';
			}
		} finally {
			renameBusy = false;
		}
	}

	async function toggleArchive() {
		if (!list || archiveBusy) {
			return;
		}

		const next = list.status === 'open' ? 'archived' : 'open';
		archiveBusy = true;
		try {
			const updated = await updateShoppingList(list.id, { status: next });
			list = updated;
			toastTone = 'success';
			toast = next === 'archived' ? 'Lista arquivada.' : 'Lista reaberta.';
			if (next === 'archived') {
				await goto('/shopping');
			}
		} catch (failure) {
			toastTone = 'error';
			toast =
				failure instanceof ApiError ? failure.message : 'Não foi possível alterar a lista.';
		} finally {
			archiveBusy = false;
		}
	}

	async function clearChecked() {
		if (!list || clearBusy) {
			return;
		}

		clearBusy = true;
		clearError = '';
		try {
			await clearCheckedItems(list.id);
			items = items.filter((item) => !item.checked);
			clearOpen = false;
			toastTone = 'success';
			toast = 'Itens do carrinho removidos.';
		} catch (failure) {
			clearError =
				failure instanceof ApiError ? failure.message : 'Não foi possível limpar os marcados.';
		} finally {
			clearBusy = false;
		}
	}

	async function checkout() {
		if (!list || checkoutBusy) {
			return;
		}

		checkoutBusy = true;
		try {
			const result = await checkoutShoppingList(list.id);
			items = items.filter((item) => !item.checked);
			list = await getShoppingList(list.id);
			toastTone = 'success';
			toast =
				result.stored === 0
					? 'Nada marcado para guardar.'
					: `${result.stored} ${result.stored === 1 ? 'item guardado' : 'itens guardados'} no estoque.`;
		} catch (failure) {
			toastTone = 'error';
			toast =
				failure instanceof ApiError
					? failure.message
					: 'Não foi possível guardar as compras no estoque.';
		} finally {
			checkoutBusy = false;
		}
	}

	async function removeList() {
		if (!list || deleteBusy) {
			return;
		}

		deleteBusy = true;
		deleteError = '';
		try {
			await deleteShoppingList(list.id);
			await goto('/shopping');
		} catch (failure) {
			deleteError =
				failure instanceof ApiError ? failure.message : 'Não foi possível excluir a lista.';
		} finally {
			deleteBusy = false;
		}
	}
</script>

<div class="space-y-6">
	<header class="space-y-3">
		<p class="text-sm text-stone-500">
			<a href="/shopping" class="hover:underline">Compras</a>
		</p>

		{#if loading}
			<h1 class="text-2xl font-semibold tracking-tight">Lista</h1>
		{:else if list}
			<div class="flex flex-wrap items-start justify-between gap-3">
				<div class="min-w-0">
					<h1 class="truncate text-2xl font-semibold tracking-tight">{list.name}</h1>
					<p class="mt-1 text-sm text-stone-500">
						{list.status === 'archived' ? 'Lista arquivada' : 'Lista aberta'}
					</p>
				</div>
			</div>

			<div class="flex flex-wrap gap-2">
				<Button variant="secondary" onclick={openRename}>Renomear</Button>
				<Button variant="secondary" loading={archiveBusy} onclick={toggleArchive}>
					{list.status === 'archived' ? 'Reabrir' : 'Arquivar'}
				</Button>
				{#if checkedCount > 0}
					<Button loading={checkoutBusy} onclick={checkout}>Guardar no estoque</Button>
					<Button variant="secondary" onclick={() => (clearOpen = true)}>
						Descartar marcados
					</Button>
				{/if}
				{#if items.length === 0}
					<Button variant="ghost" onclick={() => (deleteOpen = true)}>Excluir lista</Button>
				{/if}
			</div>
		{/if}
	</header>

	{#if toast}
		<Alert tone={toastTone}>{toast}</Alert>
	{/if}

	{#if loading}
		<p class="text-sm text-stone-500">Carregando…</p>
	{:else if error}
		<Alert>{error}</Alert>
		<div class="flex flex-wrap gap-2">
			<Button variant="secondary" onclick={() => load()}>Tentar de novo</Button>
			<a
				href="/shopping"
				class="inline-flex min-h-11 items-center rounded-lg px-4 text-sm font-medium text-stone-700 hover:bg-stone-100"
			>
				Voltar às compras
			</a>
		</div>
	{:else if list}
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

<Dialog open={renameOpen} title="Renomear lista" onclose={() => (renameOpen = false)}>
	<form class="space-y-4" onsubmit={rename}>
		<Field
			label="Nome da lista"
			name="name"
			bind:value={renameName}
			error={renameFields.name}
			autocomplete="off"
			required
		/>
		{#if renameError}
			<Alert>{renameError}</Alert>
		{/if}
		<div class="flex justify-end gap-2">
			<Button variant="ghost" onclick={() => (renameOpen = false)}>Cancelar</Button>
			<Button type="submit" loading={renameBusy}>Salvar</Button>
		</div>
	</form>
</Dialog>

<Dialog open={clearOpen} title="Descartar marcados" onclose={() => (clearOpen = false)}>
	<div class="space-y-4">
		<p class="text-sm leading-relaxed text-stone-600">
			Apagar os {checkedCount} itens marcados sem guardar no estoque? A lista continua aberta para a
			próxima compra.
		</p>
		{#if clearError}
			<Alert>{clearError}</Alert>
		{/if}
		<div class="flex justify-end gap-2">
			<Button variant="ghost" onclick={() => (clearOpen = false)}>Cancelar</Button>
			<Button loading={clearBusy} onclick={clearChecked}>Apagar marcados</Button>
		</div>
	</div>
</Dialog>

<Dialog open={deleteOpen} title="Excluir lista" onclose={() => (deleteOpen = false)}>
	<div class="space-y-4">
		<p class="text-sm leading-relaxed text-stone-600">
			Excluir a lista vazia? O histórico deixa de existir; se ela já teve itens, arquive em vez de
			excluir.
		</p>
		{#if deleteError}
			<Alert>{deleteError}</Alert>
		{/if}
		<div class="flex justify-end gap-2">
			<Button variant="ghost" onclick={() => (deleteOpen = false)}>Cancelar</Button>
			<Button loading={deleteBusy} onclick={removeList}>Excluir</Button>
		</div>
	</div>
</Dialog>

{#if editItem}
	<ItemDialog
		item={editItem}
		onclose={() => (editItem = null)}
		onsave={saveItem}
		ondelete={removeItem}
	/>
{/if}
