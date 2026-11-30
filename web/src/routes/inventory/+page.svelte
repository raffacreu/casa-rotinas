<script lang="ts">
	import { onMount } from 'svelte';
	import { ApiError } from '$lib/api/client';
	import {
		adjustInventoryItem,
		consumeInventoryItem,
		createInventoryItem,
		deleteInventoryItem,
		finishInventoryItem,
		listInventory,
		listInventoryMovements,
		updateInventoryItem,
		INVENTORY_LOCATIONS,
		LOCATION_LABELS,
		MOVEMENT_LABELS,
		type InventoryItem,
		type InventoryItemInput,
		type InventoryLocation,
		type InventoryMovement
	} from '$lib/api/inventory';
	import {
		SHOPPING_CATEGORIES,
		SHOPPING_CATEGORY_LABELS,
		type ShoppingCategory
	} from '$lib/api/shopping';
	import { formatNumeric } from '$lib/dates';
	import {
		categoryLabel,
		filterInventory,
		groupInventory,
		locationLabel,
		quantityLabel,
		signedQuantity
	} from '$lib/inventory/helpers';
	import InventoryDialog from '$lib/inventory/InventoryDialog.svelte';
	import { startPolling } from '$lib/polling';
	import Alert from '$lib/ui/Alert.svelte';
	import Button from '$lib/ui/Button.svelte';
	import Dialog from '$lib/ui/Dialog.svelte';

	let items = $state<InventoryItem[]>([]);
	let loading = $state(true);
	let error = $state('');
	let toast = $state('');
	let toastTone = $state<'success' | 'error'>('success');
	let busy = $state<string[]>([]);

	let search = $state('');
	let category = $state<ShoppingCategory | 'all'>('all');
	let location = $state<InventoryLocation | 'all'>('all');
	let mode = $state<'all' | 'low' | 'empty'>('all');

	const MODES: { key: 'all' | 'low' | 'empty'; label: string }[] = [
		{ key: 'all', label: 'Todos' },
		{ key: 'low', label: 'Acabando' },
		{ key: 'empty', label: 'Sem estoque' }
	];

	let createOpen = $state(false);
	let editItem = $state<InventoryItem | null>(null);

	let historyItem = $state<InventoryItem | null>(null);
	let movements = $state<InventoryMovement[]>([]);
	let historyLoading = $state(false);
	let historyError = $state('');

	onMount(() => {
		void load();
		return startPolling(() => load(false));
	});

	$effect(() => {
		if (!toast) {
			return;
		}
		const timer = setTimeout(() => (toast = ''), 4000);
		return () => clearTimeout(timer);
	});

	const filtered = $derived(
		filterInventory(items, { search, category, location })
	);
	const groups = $derived(groupInventory(filtered));
	const sections = $derived.by(() => {
		if (mode === 'low') {
			return [{ key: 'low', title: 'Acabando', items: groups.low }];
		}
		if (mode === 'empty') {
			return [{ key: 'empty', title: 'Sem estoque', items: groups.empty }];
		}
		return [
			{ key: 'empty', title: 'Sem estoque', items: groups.empty },
			{ key: 'low', title: 'Acabando', items: groups.low },
			{ key: 'ok', title: 'No estoque', items: groups.ok }
		].filter((section) => section.items.length > 0);
	});
	const visibleSections = $derived(sections.filter((section) => section.items.length > 0));

	async function load(showSpinner = true) {
		if (showSpinner) {
			loading = true;
		}
		error = '';
		try {
			items = await listInventory();
		} catch (failure) {
			const message =
				failure instanceof ApiError ? failure.message : 'Não foi possível carregar o estoque.';
			if (items.length > 0) {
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

	async function mutate(item: InventoryItem, action: () => Promise<InventoryItem>) {
		if (busy.includes(item.id)) {
			return;
		}

		busy = [...busy, item.id];
		try {
			const updated = await action();
			items = items.map((candidate) => (candidate.id === updated.id ? updated : candidate));
		} catch (failure) {
			toastTone = 'error';
			toast =
				failure instanceof ApiError ? failure.message : 'Não foi possível atualizar o item.';
		} finally {
			busy = busy.filter((id) => id !== item.id);
		}
	}

	async function consumeOne(item: InventoryItem) {
		const amount = Math.min(1, item.quantity);
		if (amount <= 0) {
			return;
		}
		await mutate(item, () => consumeInventoryItem(item.id, amount));
	}

	async function addOne(item: InventoryItem) {
		const quantity = Math.round((item.quantity + 1) * 1000) / 1000;
		await mutate(item, () => adjustInventoryItem(item.id, quantity, 'ajuste rápido'));
	}

	async function finish(item: InventoryItem) {
		if (busy.includes(item.id)) {
			return;
		}

		busy = [...busy, item.id];
		try {
			const result = await finishInventoryItem(item.id);
			items = items.map((candidate) => (candidate.id === result.item.id ? result.item : candidate));
			toastTone = 'success';
			toast = result.shoppingItemCreated
				? `“${item.name}” foi para a lista de compras.`
				: `“${item.name}” já estava na lista de compras.`;
		} catch (failure) {
			toastTone = 'error';
			toast =
				failure instanceof ApiError ? failure.message : 'Não foi possível marcar como acabou.';
		} finally {
			busy = busy.filter((id) => id !== item.id);
		}
	}

	async function save(input: InventoryItemInput) {
		if (!editItem) {
			const created = await createInventoryItem(input);
			items = [...items, created];
			toastTone = 'success';
			toast = 'Item adicionado ao estoque.';
			return;
		}

		const quantity = input.quantity;
		const updateInput: InventoryItemInput = {
			name: input.name,
			category: input.category,
			location: input.location,
			minQuantity: input.minQuantity,
			notes: input.notes
		};
		const updated = await updateInventoryItem(editItem.id, updateInput);
		items = items.map((candidate) => (candidate.id === updated.id ? updated : candidate));

		if (quantity !== undefined && quantity !== editItem.quantity) {
			const adjusted = await adjustInventoryItem(editItem.id, quantity, 'contagem');
			items = items.map((candidate) => (candidate.id === adjusted.id ? adjusted : candidate));
		}

		toastTone = 'success';
		toast = 'Item atualizado.';
	}

	async function removeItem() {
		const target = editItem;
		if (!target) {
			return;
		}
		await deleteInventoryItem(target.id);
		items = items.filter((candidate) => candidate.id !== target.id);
		toastTone = 'success';
		toast = 'Item removido do estoque.';
	}

	function openCreate() {
		editItem = null;
		createOpen = true;
	}

	function openEdit(item: InventoryItem) {
		createOpen = false;
		editItem = item;
	}

	async function openHistory(item: InventoryItem) {
		historyItem = item;
		movements = [];
		historyError = '';
		historyLoading = true;
		try {
			movements = await listInventoryMovements(item.id);
		} catch (failure) {
			historyError =
				failure instanceof ApiError ? failure.message : 'Não foi possível carregar o histórico.';
		} finally {
			historyLoading = false;
		}
	}

	function clearFilters() {
		search = '';
		category = 'all';
		location = 'all';
		mode = 'all';
	}
</script>

<div class="space-y-6">
	<header class="flex flex-wrap items-start justify-between gap-3">
		<div>
			<h1 class="text-2xl font-semibold tracking-tight">Estoque</h1>
			<p class="mt-1 text-sm text-stone-500">O que tem em casa, sem abrir o armário.</p>
		</div>
		<Button onclick={openCreate}>Novo item</Button>
	</header>

	{#if toast}
		<Alert tone={toastTone}>{toast}</Alert>
	{/if}

	{#if loading}
		<div class="space-y-3" aria-busy="true">
			<div class="h-20 animate-pulse rounded-2xl bg-white ring-1 ring-stone-200"></div>
			<div class="h-20 animate-pulse rounded-2xl bg-white ring-1 ring-stone-200"></div>
			<div class="h-20 animate-pulse rounded-2xl bg-white ring-1 ring-stone-200"></div>
			<span class="sr-only">Carregando estoque…</span>
		</div>
	{:else if error}
		<Alert>{error}</Alert>
		<Button variant="secondary" onclick={() => load()}>Tentar de novo</Button>
	{:else}
		<div class="space-y-2">
			<label for="inventory-search" class="sr-only">Buscar no estoque</label>
			<input
				id="inventory-search"
				bind:value={search}
				type="search"
				placeholder="Buscar item…"
				autocomplete="off"
				class="min-h-11 w-full rounded-lg border border-stone-300 bg-white px-3 text-sm text-stone-900 placeholder:text-stone-400 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
			/>

			<div class="grid grid-cols-2 gap-2">
				<label class="block">
					<span class="sr-only">Filtrar por categoria</span>
					<select
						bind:value={category}
						class="min-h-11 w-full rounded-lg border border-stone-300 bg-white px-3 text-sm text-stone-900 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
					>
						<option value="all">Todas as categorias</option>
						{#each SHOPPING_CATEGORIES as option (option)}
							<option value={option}>{SHOPPING_CATEGORY_LABELS[option]}</option>
						{/each}
					</select>
				</label>

				<label class="block">
					<span class="sr-only">Filtrar por local</span>
					<select
						bind:value={location}
						class="min-h-11 w-full rounded-lg border border-stone-300 bg-white px-3 text-sm text-stone-900 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
					>
						<option value="all">Todos os locais</option>
						{#each INVENTORY_LOCATIONS as option (option)}
							<option value={option}>{LOCATION_LABELS[option]}</option>
						{/each}
					</select>
				</label>
			</div>

			<div class="-mx-1 flex gap-2 overflow-x-auto px-1 pb-1" aria-label="Filtrar o estoque">
				{#each MODES as option (option.key)}
					<button
						type="button"
						class="inline-flex min-h-11 shrink-0 items-center rounded-full px-3.5 text-sm {mode ===
						option.key
							? 'bg-indigo-600 font-medium text-white'
							: 'bg-white text-stone-600 ring-1 ring-stone-200 hover:bg-stone-50'}"
						aria-pressed={mode === option.key}
						onclick={() => (mode = option.key)}
					>
						{option.label}
					</button>
				{/each}
			</div>
		</div>

		{#if filtered.length === 0}
			{#if items.length === 0}
				<section class="rounded-2xl bg-white p-6 text-center ring-1 ring-stone-200">
					<p class="text-sm font-medium text-stone-700">Estoque vazio</p>
					<p class="mx-auto mt-1 max-w-sm text-xs leading-relaxed text-stone-500">
						Adicione o primeiro item para acompanhar o que tem na despensa, na geladeira e no
						freezer.
					</p>
					<Button onclick={openCreate}>Adicionar item</Button>
				</section>
			{:else}
				<section class="rounded-2xl bg-white p-6 text-center ring-1 ring-stone-200">
					<p class="text-sm font-medium text-stone-700">Nada encontrado.</p>
					<p class="mt-1 text-xs text-stone-500">Ajuste a busca ou os filtros.</p>
					<Button variant="secondary" onclick={clearFilters}>Limpar filtros</Button>
				</section>
			{/if}
		{:else if visibleSections.length === 0}
			<section class="rounded-2xl bg-white p-6 text-center ring-1 ring-stone-200">
				<p class="text-sm font-medium text-stone-700">Nada por aqui.</p>
				<p class="mt-1 text-xs text-stone-500">
					{mode === 'low' ? 'Nenhum item acabando agora.' : 'Nenhum item sem estoque.'}
				</p>
				<Button variant="secondary" onclick={() => (mode = 'all')}>Ver todos</Button>
			</section>
		{:else}
			{#each visibleSections as section (section.key)}
				<section class="space-y-2">
					<h2 class="text-xs font-semibold uppercase tracking-wide text-stone-500">
						{section.title} ({section.items.length})
					</h2>
					<ul
						class="divide-y divide-stone-100 overflow-hidden rounded-2xl bg-white ring-1 ring-stone-200"
					>
						{#each section.items as item (item.id)}
							<li class="px-4 py-3">
								<div class="flex items-start justify-between gap-3">
									<div class="min-w-0">
										<p class="truncate text-sm font-medium text-stone-900">{item.name}</p>
										<p class="mt-0.5 text-sm text-stone-700">
											{quantityLabel(item.quantity, item.unit)}
										</p>
										<p class="mt-0.5 text-xs text-stone-500">
											{locationLabel(item.location)} · {categoryLabel(item.category)}
											{#if item.minQuantity !== null}
												· mínimo {quantityLabel(item.minQuantity, item.unit)}
											{/if}
										</p>
										{#if item.quantity === 0}
											<span
												class="mt-1 inline-flex rounded-full bg-red-50 px-2 py-0.5 text-[11px] font-medium text-red-700 ring-1 ring-red-200"
											>
												Sem estoque
											</span>
										{:else if item.minQuantity !== null && item.quantity <= item.minQuantity}
											<span
												class="mt-1 inline-flex rounded-full bg-amber-50 px-2 py-0.5 text-[11px] font-medium text-amber-700 ring-1 ring-amber-200"
											>
												Acabando
											</span>
										{/if}
									</div>

									<div class="flex shrink-0 items-center gap-1">
										<button
											type="button"
											class="grid size-11 place-items-center rounded-lg text-lg text-stone-600 ring-1 ring-stone-200 hover:bg-stone-50 disabled:opacity-40"
											aria-label="Consumir 1 {item.name}"
											disabled={item.quantity <= 0 || busy.includes(item.id)}
											onclick={() => consumeOne(item)}
										>
											<span aria-hidden="true">−</span>
										</button>
										<button
											type="button"
											class="grid size-11 place-items-center rounded-lg text-lg text-stone-600 ring-1 ring-stone-200 hover:bg-stone-50 disabled:opacity-40"
											aria-label="Adicionar 1 {item.name}"
											disabled={busy.includes(item.id)}
											onclick={() => addOne(item)}
										>
											<span aria-hidden="true">+</span>
										</button>
									</div>
								</div>

								<div class="mt-2 flex flex-wrap items-center gap-1">
									<button
										type="button"
										class="min-h-11 rounded-lg px-3 text-sm font-medium text-stone-600 hover:bg-stone-100 disabled:opacity-40"
										disabled={busy.includes(item.id)}
										onclick={() => finish(item)}
									>
										Acabou
									</button>
									<button
										type="button"
										class="min-h-11 rounded-lg px-3 text-sm font-medium text-stone-600 hover:bg-stone-100"
										onclick={() => openHistory(item)}
									>
										Histórico
									</button>
									<button
										type="button"
										class="min-h-11 rounded-lg px-3 text-sm font-medium text-stone-600 hover:bg-stone-100"
										onclick={() => openEdit(item)}
									>
										Editar
									</button>
								</div>
							</li>
						{/each}
					</ul>
				</section>
			{/each}
		{/if}
	{/if}
</div>

{#if createOpen}
	<InventoryDialog
		item={null}
		onclose={() => (createOpen = false)}
		onsave={save}
	/>
{/if}

{#if editItem}
	<InventoryDialog
		item={editItem}
		onclose={() => (editItem = null)}
		onsave={save}
		ondelete={removeItem}
	/>
{/if}

<Dialog
	open={historyItem !== null}
	title={historyItem ? `Histórico — ${historyItem.name}` : 'Histórico'}
	onclose={() => (historyItem = null)}
>
	{#if historyLoading}
		<p class="text-sm text-stone-500">Carregando…</p>
	{:else if historyError}
		<Alert>{historyError}</Alert>
	{:else if movements.length === 0}
		<p class="text-sm text-stone-500">Nenhuma movimentação registrada ainda.</p>
	{:else}
		<ul class="max-h-80 space-y-2 overflow-y-auto">
			{#each movements as movement (movement.id)}
				<li class="rounded-lg bg-stone-50 px-3 py-2">
					<div class="flex items-baseline justify-between gap-2">
						<span class="text-sm font-medium text-stone-800">
							{MOVEMENT_LABELS[movement.reason]}
						</span>
						<span class="text-xs text-stone-500">
							{formatNumeric(movement.createdAt.slice(0, 10))}
						</span>
					</div>
					<p class="mt-0.5 text-xs text-stone-600">
						{signedQuantity(movement.delta, historyItem?.unit ?? 'un')}
						· saldo {quantityLabel(movement.quantityAfter, historyItem?.unit ?? 'un')}
					</p>
					{#if movement.note}
						<p class="text-xs text-stone-500">{movement.note}</p>
					{/if}
					<p class="text-xs text-stone-500">por {movement.createdBy.displayName}</p>
				</li>
			{/each}
		</ul>
	{/if}
</Dialog>
