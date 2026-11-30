<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { ApiError } from '$lib/api/client';
	import { deleteTask, getTask, updateTask, type Task, type TaskInput } from '$lib/api/tasks';
	import { humanize } from '$lib/rrule';
	import TaskForm from '$lib/tasks/TaskForm.svelte';
	import Alert from '$lib/ui/Alert.svelte';
	import Button from '$lib/ui/Button.svelte';

	const taskId = $derived(page.params.id ?? '');

	let task = $state<Task | null>(null);
	let loading = $state(true);
	let error = $state('');

	onMount(load);

	async function load() {
		loading = true;
		error = '';
		try {
			task = await getTask(taskId);
		} catch (failure) {
			error = failure instanceof ApiError ? failure.message : 'Não foi possível carregar a tarefa.';
		} finally {
			loading = false;
		}
	}

	async function submit(input: TaskInput) {
		await updateTask(taskId, input);
		await goto('/tasks');
	}

	async function remove() {
		await deleteTask(taskId);
		await goto('/tasks');
	}
</script>

<div class="space-y-6">
	<header>
		<p class="text-sm text-stone-500">
			<a href="/tasks" class="hover:underline">Tarefas</a>
		</p>
		<h1 class="mt-1 text-2xl font-semibold tracking-tight">Editar tarefa</h1>
	</header>

	{#if loading}
		<p class="text-sm text-stone-500">Carregando…</p>
	{:else if error}
		<Alert>{error}</Alert>
		<Button variant="secondary" onclick={load}>Tentar de novo</Button>
	{:else if task}
		{#if !task.active}
			<Alert tone="info">Esta tarefa está desativada e não gera novas ocorrências.</Alert>
		{/if}

		<div class="flex flex-wrap items-center justify-between gap-3 rounded-xl bg-white px-4 py-3 ring-1 ring-stone-200">
			<p class="text-sm text-stone-600">{humanize(task.rrule)}</p>
			<a
				href="/tasks/{task.id}/history"
				class="inline-flex min-h-11 items-center rounded-lg px-3 text-sm font-medium text-indigo-600 hover:bg-indigo-50"
			>
				Ver histórico
			</a>
		</div>

		<TaskForm {task} submitLabel="Salvar" onsubmit={submit} ondelete={remove} />
	{/if}
</div>
