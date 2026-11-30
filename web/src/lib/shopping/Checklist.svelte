<script lang="ts">
	import { tick } from 'svelte';
	import { ApiError } from '$lib/api/client';
	import { SHOPPING_CATEGORY_LABELS, type ShoppingItem } from '$lib/api/shopping';
	import { quantityLabel } from '$lib/inventory/helpers';
	import Alert from '$lib/ui/Alert.svelte';
	import {
		availableFilters,
		filterItems,
		filterLabel,
		initial,
		progress,
		splitItems,
		type CategoryFilter
	} from './checklist';

	type Props = {
		items: ShoppingItem[];
		busyIds?: string[];
		onadd: (name: string) => Promise<void>;
		oncheck: (item: ShoppingItem) => void;
		onuncheck: (item: ShoppingItem) => void;
		onedit: (item: ShoppingItem) => void;
	};

	let { items, busyIds = [], onadd, oncheck, onuncheck, onedit }: Props = $props();

	let filter = $state<CategoryFilter>('all');
	let draft = $state('');
	let adding = $state(false);
	let addError = $state('');
	let input = $state<HTMLInputElement | null>(null);

	const split = $derived(splitItems(items));
	const counts = $derived(progress(items));
	const filters = $derived(availableFilters(items));
	const visible = $derived(filterItems(split.open, filter));
	const percent = $derived(
		counts.total === 0 ? 0 : Math.round((counts.checked / counts.total) * 100)
	);

	// A refresh can empty the selected category; fall back to "Todos".
	$effect(() => {
		if (!filters.includes(filter)) {
			filter = 'all';
		}
	});

	// Empty state asks for the first item, so the input starts focused.
	$effect(() => {
		if (items.length === 0) {
			input?.focus();
		}
	});

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		const name = draft.trim();
		if (!name || adding) {
			return;
		}

		adding = true;
		addError = '';
		try {
			await onadd(name);
			draft = '';
			await tick();
			input?.focus();
		} catch (failure) {
			addError =
				failure instanceof ApiError ? failure.message : 'Não foi possível adicionar o item.';
		} finally {
			adding = false;
		}
	}

	function toggle(item: ShoppingItem) {
		if (busyIds.includes(item.id)) {
			return;
		}
		if (item.checked) {
			onuncheck(item);
		} else {
			oncheck(item);
		}
	}

	function meta(item: ShoppingItem): string {
		const parts: string[] = [];
		if (item.quantityValue != null) {
			parts.push(quantityLabel(item.quantityValue, item.unit ?? 'un'));
		} else if (item.quantity) {
			parts.push(item.quantity);
		}
		if (item.category) {
			parts.push(SHOPPING_CATEGORY_LABELS[item.category]);
		}
		return parts.join(' · ');
	}
</script>

<div class="space-y-4">
	<div class="space-y-2">
		<div class="flex items-baseline justify-between gap-3">
			<p class="text-sm font-medium text-stone-700">{counts.checked} de {counts.total}</p>
			<p class="text-xs text-stone-500">{percent}% no carrinho</p>
		</div>
		<div
			class="h-2 overflow-hidden rounded-full bg-stone-200"
			role="progressbar"
			aria-label="Progresso das compras"
			aria-valuemin="0"
			aria-valuemax="100"
			aria-valuenow={percent}
		>
			<div class="h-full rounded-full bg-indigo-600 transition-[width]" style="width: {percent}%">
			</div>
		</div>
	</div>

	{#if counts.total === 0}
		<section class="rounded-2xl bg-white p-6 text-center ring-1 ring-stone-200">
			<p class="text-sm font-medium text-stone-700">Lista vazia</p>
			<p class="mx-auto mt-1 max-w-sm text-xs leading-relaxed text-stone-500">
				Adicione o primeiro item no campo abaixo.
			</p>
		</section>
	{:else}
		{#if filters.length > 1}
			<div class="-mx-1 flex gap-2 overflow-x-auto px-1 pb-1" aria-label="Filtrar por categoria">
				{#each filters as option (option)}
					<button
						type="button"
						class="inline-flex min-h-11 shrink-0 items-center rounded-full px-3.5 text-sm {filter ===
						option
							? 'bg-indigo-600 font-medium text-white'
							: 'bg-white text-stone-600 ring-1 ring-stone-200 hover:bg-stone-50'}"
						aria-pressed={filter === option}
						onclick={() => (filter = option)}
					>
						{filterLabel(option)}
					</button>
				{/each}
			</div>
		{/if}

		{#if visible.length === 0}
			<section class="rounded-2xl bg-white p-6 text-center ring-1 ring-stone-200">
				<p class="text-sm text-stone-600">Nada em {filterLabel(filter)}.</p>
				<button
					type="button"
					class="mt-2 inline-flex min-h-11 items-center rounded-lg px-3 text-sm font-medium text-indigo-600 hover:bg-indigo-50"
					onclick={() => (filter = 'all')}
				>
					Ver todos
				</button>
			</section>
		{:else}
			<ul
				class="divide-y divide-stone-100 overflow-hidden rounded-2xl bg-white ring-1 ring-stone-200"
			>
				{#each visible as item (item.id)}
					<li class="flex items-stretch">
						<button
							type="button"
							class="flex min-h-14 min-w-0 flex-1 items-center gap-3 px-4 py-2.5 text-left hover:bg-stone-50 disabled:opacity-60"
							disabled={busyIds.includes(item.id)}
							aria-pressed="false"
							aria-label="Marcar {item.name} como comprado"
							onclick={() => toggle(item)}
						>
							<span class="size-5 shrink-0 rounded-full border-2 border-stone-300"></span>
							<span class="min-w-0 flex-1">
								<span class="block truncate text-sm text-stone-900">{item.name}</span>
								{#if meta(item)}
									<span class="block truncate text-xs text-stone-500">{meta(item)}</span>
								{/if}
							</span>
							<span
								class="grid size-7 shrink-0 place-items-center rounded-full bg-stone-100 text-[11px] font-medium text-stone-500"
								title="Adicionado por {item.createdBy.displayName}"
								aria-hidden="true"
							>
								{initial(item.createdBy.displayName)}
							</span>
						</button>
						<button
							type="button"
							class="m-1 grid size-11 shrink-0 place-items-center rounded-lg text-lg text-stone-400 hover:bg-stone-100 hover:text-stone-600"
							aria-label="Editar {item.name}"
							onclick={() => onedit(item)}
						>
							<span aria-hidden="true">⋯</span>
						</button>
					</li>
				{/each}
			</ul>
		{/if}

		{#if split.checked.length > 0}
			<details class="overflow-hidden rounded-2xl bg-white ring-1 ring-stone-200">
				<summary
					class="flex min-h-12 cursor-pointer list-none items-center justify-between px-4 py-3 text-sm font-medium text-stone-600"
				>
					<span>No carrinho ({split.checked.length})</span>
					<span class="text-xs text-stone-400">abrir</span>
				</summary>
				<ul class="divide-y divide-stone-100 border-t border-stone-100">
					{#each split.checked as item (item.id)}
						<li class="flex items-stretch">
							<button
								type="button"
								class="flex min-h-14 min-w-0 flex-1 items-center gap-3 px-4 py-2.5 text-left hover:bg-stone-50 disabled:opacity-60"
								disabled={busyIds.includes(item.id)}
								aria-pressed="true"
								aria-label="Desmarcar {item.name}"
								onclick={() => toggle(item)}
							>
								<span
									class="grid size-5 shrink-0 place-items-center rounded-full bg-indigo-600 text-[10px] font-bold text-white"
								>
									✓
								</span>
								<span class="min-w-0 flex-1">
									<span class="block truncate text-sm text-stone-400 line-through">
										{item.name}
									</span>
									<span class="block text-xs text-stone-400">no carrinho</span>
								</span>
								{#if item.checkedBy}
									<span
										class="grid size-7 shrink-0 place-items-center rounded-full bg-emerald-50 text-[11px] font-medium text-emerald-700"
										title="Marcado por {item.checkedBy.displayName}"
										aria-hidden="true"
									>
										{initial(item.checkedBy.displayName)}
									</span>
								{/if}
							</button>
							<button
								type="button"
								class="m-1 grid size-11 shrink-0 place-items-center rounded-lg text-lg text-stone-400 hover:bg-stone-100 hover:text-stone-600"
								aria-label="Editar {item.name}"
								onclick={() => onedit(item)}
							>
								<span aria-hidden="true">⋯</span>
							</button>
						</li>
					{/each}
				</ul>
			</details>
		{/if}
	{/if}

	{#if addError}
		<Alert>{addError}</Alert>
	{/if}

	<form
		class="sticky bottom-20 z-10 -mx-1 mt-2 flex gap-2 rounded-2xl bg-white/95 p-2 ring-1 ring-stone-200 backdrop-blur md:bottom-0"
		onsubmit={submit}
	>
		<label for="shopping-quick-add" class="sr-only">Adicionar item</label>
		<input
			id="shopping-quick-add"
			bind:this={input}
			bind:value={draft}
			type="text"
			name="item"
			placeholder="Adicionar item…"
			autocomplete="off"
			enterkeyhint="done"
			class="min-h-11 min-w-0 flex-1 rounded-lg border border-stone-300 bg-white px-3 text-sm text-stone-900 placeholder:text-stone-400 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
		/>
		<button
			type="submit"
			class="grid size-11 shrink-0 place-items-center rounded-lg bg-indigo-600 text-xl text-white disabled:cursor-not-allowed disabled:opacity-50"
			disabled={adding || draft.trim() === ''}
			aria-label="Adicionar item"
		>
			+
		</button>
	</form>
</div>
