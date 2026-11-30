<script lang="ts">
	import { goto } from '$app/navigation';
	import { createTask, type TaskInput } from '$lib/api/tasks';
	import TaskForm from '$lib/tasks/TaskForm.svelte';

	async function submit(input: TaskInput) {
		await createTask(input);
		await goto('/tasks');
	}
</script>

<div class="space-y-6">
	<header>
		<p class="text-sm text-stone-500">
			<a href="/tasks" class="hover:underline">Tarefas</a>
		</p>
		<h1 class="mt-1 text-2xl font-semibold tracking-tight">Nova tarefa</h1>
	</header>

	<TaskForm submitLabel="Criar tarefa" onsubmit={submit} />
</div>
