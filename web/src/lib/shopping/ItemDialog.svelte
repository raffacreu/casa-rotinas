<script lang="ts">
	import { ApiError } from '$lib/api/client';
	import {
		SHOPPING_CATEGORIES,
		SHOPPING_CATEGORY_LABELS,
		type ShoppingCategory,
		type ShoppingItem,
		type ShoppingItemInput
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
	let quantity = $state(item.quantity ?? '');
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

		saving = true;
		error = '';
		fields = {};
		try {
			await onsave({
				name: name.trim(),
				quantity: quantity.trim(),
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

		<Field
			label="Quantidade"
			name="quantity"
			bind:value={quantity}
			error={fields.quantity}
			hint="Texto livre, ex.: 2 kg, 1 pacote"
			autocomplete="off"
			required={false}
		/>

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
