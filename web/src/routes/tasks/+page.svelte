<script lang="ts">
	import { onMount } from 'svelte';
	import { ApiError } from '$lib/api/client';
	import { CATEGORY_LABELS, CATEGORY_ORDER, listTasks, type Task } from '$lib/api/tasks';
	import { humanize } from '$lib/rrule';
	import Alert from '$lib/ui/Alert.svelte';
	import Button from '$lib/ui/Button.svelte';

	const primaryLink =
		'inline-flex min-h-11 items-center justify-center rounded-lg bg-indigo-600 px-4 py-2.5 text-sm font-medium text-white hover:bg-indigo-700';

	let tasks = $state<Task[]>([]);
	let loading = $state(true);
	let error = $state('');

	onMount(load);

	async function load() {
		loading = true;
		error = '';
		try {
			tasks = await listTasks();
		} catch (failure) {
			error =
				failure instanceof ApiError ? failure.message : 'Não foi possível carregar as tarefas.';
		} finally {
			loading = false;
		}
	}

	const groups = $derived(
		CATEGORY_ORDER.map((category) => ({
			category,
			items: tasks.filter((task) => task.category === category)
		})).filter((group) => group.items.length > 0)
	);

	function initial(name: string): string {
		return name.trim().charAt(0).toUpperCase();
	}
</script>

<div class="space-y-6">
	<header class="flex items-start justify-between gap-4">
		<div>
			<h1 class="text-2xl font-semibold tracking-tight">Tarefas</h1>
			<p class="mt-1 text-sm text-stone-500">Rotinas cadastradas uma vez, sempre à mão.</p>
		</div>
		<a href="/tasks/new" class="{primaryLink} shrink-0">Nova</a>
	</header>

	{#if loading}
		<div class="space-y-3" aria-busy="true">
			<div class="h-16 animate-pulse rounded-2xl bg-white ring-1 ring-stone-200"></div>
			<div class="h-16 animate-pulse rounded-2xl bg-white ring-1 ring-stone-200"></div>
			<span class="sr-only">Carregando tarefas…</span>
		</div>
	{:else if error}
		<Alert>{error}</Alert>
		<Button variant="secondary" onclick={load}>Tentar de novo</Button>
	{:else if groups.length === 0}
		<section class="rounded-2xl bg-white p-6 text-center ring-1 ring-stone-200">
			<p class="text-sm font-medium text-stone-700">Nenhuma tarefa cadastrada ainda.</p>
			<p class="mx-auto mt-1 max-w-sm text-xs leading-relaxed text-stone-500">
				Comece pela limpeza semanal, pelo lixo ou por uma troca de filtro. Elas aparecem sozinhas
				na tela Hoje.
			</p>
			<a href="/tasks/new" class="{primaryLink} mt-4">Criar tarefa</a>
		</section>
	{:else}
		{#each groups as group (group.category)}
			<section class="space-y-2">
				<h2 class="text-xs font-semibold uppercase tracking-wide text-stone-500">
					{CATEGORY_LABELS[group.category]}
				</h2>
				<ul class="divide-y divide-stone-100 overflow-hidden rounded-2xl bg-white ring-1 ring-stone-200">
					{#each group.items as task (task.id)}
						<li>
							<a
								href="/tasks/{task.id}"
								class="flex min-h-14 items-center gap-3 px-4 py-3 hover:bg-stone-50"
							>
								<span class="min-w-0 flex-1">
									<span class="block truncate text-sm font-medium text-stone-900">
										{task.title}
									</span>
									<span class="block text-xs text-stone-500">{humanize(task.rrule)}</span>
								</span>
								{#if task.assignee}
									<span
										class="grid size-8 shrink-0 place-items-center rounded-full bg-stone-100 text-xs font-medium text-stone-600"
										title={task.assignee.displayName}
									>
										{initial(task.assignee.displayName)}
									</span>
								{/if}
							</a>
						</li>
					{/each}
				</ul>
			</section>
		{/each}
	{/if}
</div>
