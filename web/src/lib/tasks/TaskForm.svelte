<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { ApiError } from '$lib/api/client';
	import { getHousehold, type Member } from '$lib/api/household';
	import { CATEGORY_LABELS, CATEGORY_ORDER, type Category, type Task, type TaskInput } from '$lib/api/tasks';
	import { todayIn } from '$lib/dates';
	import { session } from '$lib/session.svelte';
	import Alert from '$lib/ui/Alert.svelte';
	import Button from '$lib/ui/Button.svelte';
	import Field from '$lib/ui/Field.svelte';
	import RecurrenceBuilder from '$lib/ui/RecurrenceBuilder.svelte';

	type Props = {
		task?: Task | null;
		submitLabel: string;
		onsubmit: (input: TaskInput) => Promise<void>;
		ondelete?: () => Promise<void>;
	};

	let { task = null, submitLabel, onsubmit, ondelete }: Props = $props();

	const timezone = session.current?.household.timezone ?? 'America/Sao_Paulo';

	// The form owns its fields after mount: later prop changes must not clobber
	// what the member is typing.
	const initialTask = untrack(() => task);

	let title = $state(initialTask?.title ?? '');
	let notes = $state(initialTask?.notes ?? '');
	let category = $state<Category>(initialTask?.category ?? 'chore');
	let assigneeId = $state(initialTask?.assignee?.id ?? '');
	let rrule = $state(initialTask?.rrule ?? '');
	let dtstart = $state(initialTask?.dtstart ?? todayIn(timezone));

	let members = $state<Member[]>([]);
	let fields = $state<Record<string, string>>({});
	let formError = $state('');
	let saving = $state(false);
	let deleting = $state(false);

	onMount(async () => {
		try {
			const payload = await getHousehold();
			members = payload.members;
		} catch {
			// The assignee list is a convenience; a failure must not block the form.
			members = [];
		}
	});

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		fields = {};
		formError = '';
		saving = true;

		try {
			await onsubmit({
				title,
				notes,
				category,
				assigneeId: assigneeId === '' ? null : assigneeId,
				rrule,
				dtstart
			});
		} catch (error) {
			if (error instanceof ApiError) {
				fields = error.fields;
				formError = Object.keys(error.fields).length === 0 ? error.message : '';
			} else {
				formError = 'Não foi possível salvar a tarefa.';
			}
		} finally {
			saving = false;
		}
	}

	async function remove() {
		if (!ondelete) {
			return;
		}
		if (!confirm('Excluir esta tarefa? O histórico de ocorrências é mantido.')) {
			return;
		}

		deleting = true;
		formError = '';
		try {
			await ondelete();
		} catch {
			formError = 'Não foi possível excluir a tarefa.';
			deleting = false;
		}
	}
</script>

<form class="space-y-5" onsubmit={submit} novalidate>
	{#if formError}
		<Alert>{formError}</Alert>
	{/if}

	<Field label="Título" name="title" bind:value={title} error={fields.title} placeholder="Ex.: limpar o banheiro" />

	<label class="block">
		<span class="mb-1.5 block text-sm font-medium text-stone-700">Observações</span>
		<textarea
			name="notes"
			rows="3"
			bind:value={notes}
			placeholder="Detalhes, produtos, onde guardar…"
			class="w-full rounded-lg border border-stone-300 bg-white px-3 py-2.5 text-sm text-stone-900 placeholder:text-stone-400 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
		></textarea>
		{#if fields.notes}
			<span class="mt-1 block text-xs text-red-600">{fields.notes}</span>
		{/if}
	</label>

	<div class="grid gap-4 sm:grid-cols-2">
		<label class="block">
			<span class="mb-1.5 block text-sm font-medium text-stone-700">Categoria</span>
			<select
				name="category"
				bind:value={category}
				class="min-h-11 w-full rounded-lg border border-stone-300 bg-white px-3 text-sm focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
			>
				{#each CATEGORY_ORDER as value (value)}
					<option {value}>{CATEGORY_LABELS[value]}</option>
				{/each}
			</select>
			{#if fields.category}
				<span class="mt-1 block text-xs text-red-600">{fields.category}</span>
			{/if}
		</label>

		<label class="block">
			<span class="mb-1.5 block text-sm font-medium text-stone-700">Responsável</span>
			<select
				name="assignee"
				bind:value={assigneeId}
				class="min-h-11 w-full rounded-lg border border-stone-300 bg-white px-3 text-sm focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
			>
				<option value="">Ninguém</option>
				{#each members as member (member.id)}
					<option value={member.id}>{member.display_name}</option>
				{/each}
			</select>
			{#if fields.assignee_id}
				<span class="mt-1 block text-xs text-red-600">{fields.assignee_id}</span>
			{/if}
		</label>
	</div>

	<label class="block">
		<span class="mb-1.5 block text-sm font-medium text-stone-700">Assunto</span>
		<input
			type="text"
			disabled
			value=""
			placeholder="Pessoas, pets e aparelhos chegam no próximo marco"
			class="min-h-11 w-full cursor-not-allowed rounded-lg border border-stone-300 bg-stone-100 px-3 py-2.5 text-sm text-stone-500"
		/>
		<span class="mt-1 block text-xs text-stone-500">
			Disponível quando os assuntos forem lançados (M3).
		</span>
	</label>

	<label class="block">
		<span class="mb-1.5 block text-sm font-medium text-stone-700">Primeira ocorrência</span>
		<input
			type="date"
			name="dtstart"
			required
			bind:value={dtstart}
			class="min-h-11 w-full rounded-lg border border-stone-300 bg-white px-3 py-2.5 text-sm text-stone-900 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
		/>
		{#if fields.dtstart}
			<span class="mt-1 block text-xs text-red-600">{fields.dtstart}</span>
		{:else}
			<span class="mt-1 block text-xs text-stone-500">
				No passado, as ocorrências perdidas aparecem como atrasadas.
			</span>
		{/if}
	</label>

	<div class="rounded-xl bg-white p-4 ring-1 ring-stone-200">
		<RecurrenceBuilder bind:rrule {dtstart} error={fields.rrule} />
	</div>

	<div class="flex flex-wrap gap-3">
		<Button type="submit" loading={saving}>{submitLabel}</Button>
		<a
			href="/tasks"
			class="inline-flex min-h-11 items-center rounded-lg px-4 text-sm font-medium text-stone-600 hover:bg-stone-100"
		>
			Cancelar
		</a>
		{#if ondelete}
			<button
				type="button"
				class="ml-auto inline-flex min-h-11 items-center rounded-lg px-4 text-sm font-medium text-red-600 hover:bg-red-50 disabled:opacity-50"
				disabled={deleting}
				onclick={remove}
			>
				{deleting ? 'Excluindo…' : 'Excluir'}
			</button>
		{/if}
	</div>
</form>
