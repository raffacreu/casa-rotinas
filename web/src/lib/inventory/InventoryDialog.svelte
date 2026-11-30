<script lang="ts">
	import { ApiError } from '$lib/api/client';
	import {
		INVENTORY_LOCATIONS,
		LOCATION_LABELS,
		type InventoryItem,
		type InventoryItemInput,
		type InventoryLocation
	} from '$lib/api/inventory';
	import {
		SHOPPING_CATEGORIES,
		SHOPPING_CATEGORY_LABELS,
		SHOPPING_UNITS,
		SHOPPING_UNIT_LABELS,
		type ShoppingCategory,
		type ShoppingUnit
	} from '$lib/api/shopping';
	import Alert from '$lib/ui/Alert.svelte';
	import Button from '$lib/ui/Button.svelte';
	import Dialog from '$lib/ui/Dialog.svelte';
	import Field from '$lib/ui/Field.svelte';

	type Props = {
		item: InventoryItem | null;
		onclose: () => void;
		onsave: (input: InventoryItemInput) => Promise<void>;
		ondelete?: () => Promise<void>;
	};

	let { item, onclose, onsave, ondelete }: Props = $props();

	// Mounted per item, so capturing the initial values is intended.
	// svelte-ignore state_referenced_locally
	let name = $state(item?.name ?? '');
	// svelte-ignore state_referenced_locally
	let quantity = $state(item ? String(item.quantity) : '');
	// svelte-ignore state_referenced_locally
	let unit = $state<ShoppingUnit>(item?.unit ?? 'un');
	// svelte-ignore state_referenced_locally
	let category = $state<ShoppingCategory | ''>(item?.category ?? '');
	// svelte-ignore state_referenced_locally
	let location = $state<InventoryLocation | ''>(item?.location ?? '');
	// svelte-ignore state_referenced_locally
	let minQuantity = $state(item?.minQuantity != null ? String(item.minQuantity) : '');
	// svelte-ignore state_referenced_locally
	let notes = $state(item?.notes ?? '');

	let saving = $state(false);
	let deleting = $state(false);
	let confirmDelete = $state(false);
	let error = $state('');
	let fields = $state<Record<string, string>>({});

	const editing = $derived(item !== null);

	function parseNumber(raw: string): number | null {
		const normalized = raw.trim().replace(',', '.');
		if (normalized === '') {
			return null;
		}
		const value = Number(normalized);
		return Number.isNaN(value) ? null : value;
	}

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (saving) {
			return;
		}

		const amount = parseNumber(quantity);
		const minimum = parseNumber(minQuantity);
		const nextFields: Record<string, string> = {};

		if (name.trim() === '') {
			nextFields.name = 'informe o nome do item';
		}
		if (amount === null || amount < 0) {
			nextFields.quantity = 'informe uma quantidade maior ou igual a zero';
		}
		if (minimum !== null && minimum < 0) {
			nextFields.min_quantity = 'informe um mínimo maior ou igual a zero';
		}
		if (Object.keys(nextFields).length > 0) {
			fields = nextFields;
			return;
		}

		saving = true;
		error = '';
		fields = {};
		try {
			await onsave({
				name: name.trim(),
				quantity: amount ?? 0,
				unit,
				category: category === '' ? null : category,
				location: location === '' ? null : location,
				minQuantity: minimum,
				notes: notes.trim()
			});
			onclose();
		} catch (failure) {
			if (failure instanceof ApiError) {
				error = failure.message;
				fields = failure.fields;
			} else {
				error = 'Não foi possível salvar o item.';
			}
		} finally {
			saving = false;
		}
	}

	async function remove() {
		if (!ondelete || deleting) {
			return;
		}
		if (!confirmDelete) {
			confirmDelete = true;
			return;
		}

		deleting = true;
		error = '';
		try {
			await ondelete();
			onclose();
		} catch (failure) {
			error =
				failure instanceof ApiError ? failure.message : 'Não foi possível excluir o item.';
		} finally {
			deleting = false;
			confirmDelete = false;
		}
	}
</script>

<Dialog title={editing ? 'Editar item do estoque' : 'Novo item no estoque'} open={true} {onclose}>
	<form class="space-y-4" onsubmit={submit}>
		<Field
			label="Item"
			name="name"
			bind:value={name}
			error={fields.name}
			autocomplete="off"
			required
		/>

		<div class="grid grid-cols-[1fr_auto] gap-3">
			<label class="block">
				<span class="mb-1.5 block text-sm font-medium text-stone-700">Quantidade</span>
				<input
					name="quantity"
					type="text"
					inputmode="decimal"
					bind:value={quantity}
					placeholder="0"
					class="min-h-11 w-full rounded-lg border border-stone-300 bg-white px-3 text-sm text-stone-900 placeholder:text-stone-400 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
				/>
				{#if fields.quantity}
					<span class="mt-1 block text-xs text-red-600">{fields.quantity}</span>
				{/if}
			</label>

			<label class="block">
				<span class="mb-1.5 block text-sm font-medium text-stone-700">Unidade</span>
				<select
					name="unit"
					bind:value={unit}
					disabled={editing}
					class="min-h-11 rounded-lg border border-stone-300 bg-white px-3 text-sm text-stone-900 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200 disabled:bg-stone-100"
				>
					{#each SHOPPING_UNITS as option (option)}
						<option value={option}>{SHOPPING_UNIT_LABELS[option]}</option>
					{/each}
				</select>
			</label>
		</div>

		<div class="grid gap-3 sm:grid-cols-2">
			<label class="block">
				<span class="mb-1.5 block text-sm font-medium text-stone-700">Categoria</span>
				<select
					name="category"
					bind:value={category}
					class="min-h-11 w-full rounded-lg border border-stone-300 bg-white px-3 text-sm text-stone-900 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
				>
					<option value="">Sem categoria</option>
					{#each SHOPPING_CATEGORIES as option (option)}
						<option value={option}>{SHOPPING_CATEGORY_LABELS[option]}</option>
					{/each}
				</select>
			</label>

			<label class="block">
				<span class="mb-1.5 block text-sm font-medium text-stone-700">Local</span>
				<select
					name="location"
					bind:value={location}
					class="min-h-11 w-full rounded-lg border border-stone-300 bg-white px-3 text-sm text-stone-900 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
				>
					<option value="">Sem local</option>
					{#each INVENTORY_LOCATIONS as option (option)}
						<option value={option}>{LOCATION_LABELS[option]}</option>
					{/each}
				</select>
			</label>
		</div>

		<label class="block">
			<span class="mb-1.5 block text-sm font-medium text-stone-700">Estoque mínimo</span>
			<input
				name="min_quantity"
				type="text"
				inputmode="decimal"
				bind:value={minQuantity}
				placeholder="Sem alerta"
				class="min-h-11 w-full rounded-lg border border-stone-300 bg-white px-3 text-sm text-stone-900 placeholder:text-stone-400 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
			/>
			{#if fields.min_quantity}
				<span class="mt-1 block text-xs text-red-600">{fields.min_quantity}</span>
			{:else}
				<span class="mt-1 block text-xs text-stone-500">
					Abaixo ou igual a este valor o item aparece em “Acabando”.
				</span>
			{/if}
		</label>

		<label class="block">
			<span class="mb-1.5 block text-sm font-medium text-stone-700">Observações</span>
			<textarea
				name="notes"
				bind:value={notes}
				rows="2"
				class="w-full rounded-lg border border-stone-300 bg-white px-3 py-2.5 text-sm text-stone-900 placeholder:text-stone-400 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
			></textarea>
			{#if fields.notes}
				<span class="mt-1 block text-xs text-red-600">{fields.notes}</span>
			{/if}
		</label>

		{#if error}
			<Alert>{error}</Alert>
		{/if}

		<div class="flex flex-wrap items-center justify-end gap-2 pt-1">
			<Button variant="ghost" onclick={onclose}>Cancelar</Button>
			<Button type="submit" loading={saving}>Salvar</Button>
		</div>

		{#if editing && ondelete}
			<div class="border-t border-stone-100 pt-3">
				<Button variant="ghost" loading={deleting} onclick={remove}>
					{#if confirmDelete}
						Confirmar exclusão
					{:else}
						Excluir do estoque
					{/if}
				</Button>
			</div>
		{/if}
	</form>
</Dialog>
