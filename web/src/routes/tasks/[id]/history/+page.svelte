<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { ApiError } from '$lib/api/client';
	import {
		listTaskOccurrences,
		reopenOccurrence,
		type Occurrence,
		type OccurrenceStatus
	} from '$lib/api/occurrences';
	import { getTask, type Task } from '$lib/api/tasks';
	import { formatShort } from '$lib/dates';
	import { humanize } from '$lib/rrule';
	import Alert from '$lib/ui/Alert.svelte';
	import Button from '$lib/ui/Button.svelte';

	const taskId = $derived(page.params.id ?? '');

	const STATUS_LABELS: Record<OccurrenceStatus, string> = {
		pending: 'Pendente',
		done: 'Concluída',
		skipped: 'Pulada'
	};

	const STATUS_TONES: Record<OccurrenceStatus, string> = {
		pending: 'bg-stone-100 text-stone-600',
		done: 'bg-emerald-50 text-emerald-700',
		skipped: 'bg-amber-50 text-amber-700'
	};

	let task = $state<Task | null>(null);
	let occurrences = $state<Occurrence[]>([]);
	let loading = $state(true);
	let error = $state('');
	let actionError = $state('');
	let reopening = $state('');

	onMount(load);

	async function load() {
		loading = true;
		error = '';
		try {
			const [loadedTask, loadedOccurrences] = await Promise.all([
				getTask(taskId),
				listTaskOccurrences(taskId)
			]);
			task = loadedTask;
			// Newest first: history reads top-down.
			occurrences = [...loadedOccurrences].reverse();
		} catch (failure) {
			error =
				failure instanceof ApiError ? failure.message : 'Não foi possível carregar o histórico.';
		} finally {
			loading = false;
		}
	}

	// The API enforces the 24h window; hiding the button after that avoids an
	// action that can only fail.
	function canReopen(occurrence: Occurrence): boolean {
		if (occurrence.status === 'pending' || !occurrence.completedAt) {
			return false;
		}
		return Date.now() - Date.parse(occurrence.completedAt) < 24 * 60 * 60 * 1000;
	}

	async function reopen(occurrence: Occurrence) {
		reopening = occurrence.id;
		actionError = '';
		try {
			await reopenOccurrence(occurrence.id);
			await load();
		} catch (failure) {
			actionError =
				failure instanceof ApiError ? failure.message : 'Não foi possível reabrir a ocorrência.';
		} finally {
			reopening = '';
		}
	}

	function when(occurrence: Occurrence): string {
		if (!occurrence.completedAt) {
			return '';
		}
		const date = new Date(occurrence.completedAt);
		return new Intl.DateTimeFormat('pt-BR', {
			day: '2-digit',
			month: '2-digit',
			hour: '2-digit',
			minute: '2-digit'
		}).format(date);
	}
</script>

<div class="space-y-6">
	<header>
		<p class="text-sm text-stone-500">
			<a href="/tasks" class="hover:underline">Tarefas</a>
			{#if task}
				· <a href="/tasks/{task.id}" class="hover:underline">{task.title}</a>
			{/if}
		</p>
		<h1 class="mt-1 text-2xl font-semibold tracking-tight">Histórico</h1>
		{#if task}
			<p class="mt-1 text-sm text-stone-500">{humanize(task.rrule)}</p>
		{/if}
	</header>

	{#if loading}
		<p class="text-sm text-stone-500">Carregando…</p>
	{:else if error}
		<Alert>{error}</Alert>
		<Button variant="secondary" onclick={load}>Tentar de novo</Button>
	{:else if occurrences.length === 0}
		<section class="rounded-2xl bg-white p-6 text-center ring-1 ring-stone-200">
			<p class="text-sm font-medium text-stone-700">Nada registrado ainda.</p>
			<p class="mt-1 text-xs text-stone-500">
				Quando alguém concluir ou pular esta tarefa, o registro aparece aqui.
			</p>
			{#if task}
				<a
					href="/tasks/{task.id}"
					class="mt-4 inline-flex min-h-11 items-center rounded-lg bg-indigo-600 px-4 text-sm font-medium text-white hover:bg-indigo-700"
				>
					Abrir tarefa
				</a>
			{/if}
		</section>
	{:else}
		{#if actionError}
			<Alert>{actionError}</Alert>
		{/if}

		<ul class="divide-y divide-stone-100 overflow-hidden rounded-2xl bg-white ring-1 ring-stone-200">
			{#each occurrences as occurrence (occurrence.id)}
				<li class="flex flex-wrap items-center gap-3 px-4 py-3">
					<span class="w-14 shrink-0 text-sm font-medium text-stone-900">
						{formatShort(occurrence.dueOn)}
					</span>
					<span class="rounded-full px-2 py-0.5 text-xs font-medium {STATUS_TONES[occurrence.status]}">
						{STATUS_LABELS[occurrence.status]}
					</span>
					<span class="min-w-0 flex-1 text-xs text-stone-500">
						{#if occurrence.completedBy}
							{occurrence.completedBy.displayName} · {when(occurrence)}
						{:else}
							—
						{/if}
						{#if occurrence.note}
							<span class="mt-0.5 block text-stone-600">“{occurrence.note}”</span>
						{/if}
					</span>
					{#if canReopen(occurrence)}
						<button
							type="button"
							class="inline-flex min-h-11 items-center rounded-lg px-3 text-xs font-medium text-indigo-600 hover:bg-indigo-50 disabled:opacity-50"
							disabled={reopening === occurrence.id}
							onclick={() => reopen(occurrence)}
						>
							{reopening === occurrence.id ? 'Reabrindo…' : 'Reabrir'}
						</button>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
</div>
