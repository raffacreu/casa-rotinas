<script lang="ts">
	import { ApiError } from '$lib/api/client';
	import {
		SHOPPING_CATEGORIES,
		SHOPPING_CATEGORY_LABELS,
		SHOPPING_UNITS,
		SHOPPING_UNIT_LABELS,
		type ShoppingCategory,
		type ShoppingItem,
		type ShoppingItemInput,
		type ShoppingUnit
	} from '$lib/api/shopping';
	import Alert from '$lib/ui/Alert.svelte';
	import Button from '$lib/ui/Button.svelte';
	import Dialog from '$lib/ui/Dialog.svelte';
	import Field from '$lib/ui/Field.svelte';

	type Props = {
		item: ShoppingItem;
		onclose: () => void;
		onsave: (input: ShoppingItemInput) => Promise<void>;
		ondelete: () => Promise<void>;
	};

	let { item, onclose, onsave, ondelete }: Props = $props();

	// The dialog is mounted per item, so capturing the initial values is intended.
	// svelte-ignore state_referenced_locally
	let name = $state(item.name);
	// svelte-ignore state_referenced_locally
	let quantity = $state(item.quantityValue != null ? String(item.quantityValue) : '');
	// svelte-ignore state_referenced_locally
	let unit = $state<ShoppingUnit>(item.unit ?? 'un');
	// svelte-ignore state_referenced_locally
	let category = $state<ShoppingCategory | ''>(item.category ?? '');
	let saving = $state(false);
	let deleting = $state(false);
	let confirmDelete = $state(false);
	let error = $state('');
	let fields = $state<Record<string, string>>({});

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (saving) {
			return;
		}

		const raw = quantity.trim().replace(',', '.');
		const amount = raw === '' ? 0 : Number(raw);
		if (Number.isNaN(amount) || amount < 0) {
			fields = { quantity_value: 'informe uma quantidade válida' };
			return;
		}

		saving = true;
		error = '';
		fields = {};
		try {
			await onsave({
				name: name.trim(),
				// Clearing the field removes the structured amount; zero tells the
				// API to clear both quantity_value and unit.
				quantity: '',
				quantityValue: amount === 0 ? null : amount,
				unit: amount === 0 ? null : unit,
				category: category === '' ? null : category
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
		if (deleting) {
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

<Dialog title="Editar item" open={true} {onclose}>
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
					name="quantity_value"
					type="text"
					inputmode="decimal"
					bind:value={quantity}
					placeholder="—"
					class="min-h-11 w-full rounded-lg border border-stone-300 bg-white px-3 text-sm text-stone-900 placeholder:text-stone-400 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
				/>
				{#if fields.quantity_value}
					<span class="mt-1 block text-xs text-red-600">{fields.quantity_value}</span>
				{:else}
					<span class="mt-1 block text-xs text-stone-500">
						Vai para o estoque ao guardar as compras.
					</span>
				{/if}
			</label>

			<label class="block">
				<span class="mb-1.5 block text-sm font-medium text-stone-700">Unidade</span>
				<select
					name="unit"
					bind:value={unit}
					class="min-h-11 rounded-lg border border-stone-300 bg-white px-3 text-sm text-stone-900 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
				>
					{#each SHOPPING_UNITS as option (option)}
						<option value={option}>{SHOPPING_UNIT_LABELS[option]}</option>
					{/each}
				</select>
			</label>
		</div>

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

		{#if error}
			<Alert>{error}</Alert>
		{/if}

		<div class="flex flex-wrap items-center justify-end gap-2 pt-1">
			<Button variant="ghost" onclick={onclose}>Cancelar</Button>
			<Button type="submit" loading={saving}>Salvar</Button>
		</div>

		<div class="border-t border-stone-100 pt-3">
			<Button variant="ghost" loading={deleting} onclick={remove}>
				{#if confirmDelete}
					Confirmar exclusão
				{:else}
					Excluir item
				{/if}
			</Button>
		</div>
	</form>
</Dialog>
