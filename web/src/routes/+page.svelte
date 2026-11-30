<script lang="ts">
	import { onMount } from 'svelte';
	import { ApiError } from '$lib/api/client';
	import {
		completeOccurrence,
		listOccurrences,
		skipOccurrence,
		type Occurrence
	} from '$lib/api/occurrences';
	import { formatLong, formatNumeric, formatShort, formatWeekday, todayIn } from '$lib/dates';
	import { session } from '$lib/session.svelte';
	import OccurrenceRow from '$lib/tasks/OccurrenceRow.svelte';
	import Alert from '$lib/ui/Alert.svelte';
	import Button from '$lib/ui/Button.svelte';
	import Dialog from '$lib/ui/Dialog.svelte';

	const timezone = $derived(session.current?.household.timezone ?? 'America/Sao_Paulo');
	const firstName = $derived(session.current?.user.display_name.split(' ')[0] ?? '');
	const householdName = $derived(session.current?.household.name ?? '');
	const todayLabel = $derived(formatLong(todayIn(timezone)));

	let loading = $state(true);
	let error = $state('');
	let overdue = $state<Occurrence[]>([]);
	let today = $state<Occurrence[]>([]);
	let upcoming = $state<Occurrence[]>([]);
	let busy = $state<string[]>([]);
	let toast = $state('');
	let toastTone = $state<'success' | 'error'>('success');

	let skipTarget = $state<Occurrence | null>(null);
	let skipNote = $state('');
	let skipSaving = $state(false);
	let skipFields = $state<Record<string, string>>({});
	let skipError = $state('');

	onMount(load);

	async function load() {
		loading = true;
		error = '';
		try {
			const [overdueItems, todayItems, upcomingItems] = await Promise.all([
				listOccurrences({ bucket: 'overdue' }),
				listOccurrences({ bucket: 'today' }),
				listOccurrences({ bucket: 'upcoming' })
			]);
			overdue = overdueItems;
			today = todayItems;
			upcoming = upcomingItems;
		} catch (failure) {
			error =
				failure instanceof ApiError ? failure.message : 'Não foi possível carregar o dia.';
		} finally {
			loading = false;
		}
	}

	async function complete(occurrence: Occurrence) {
		if (busy.includes(occurrence.id)) {
			return;
		}

		busy = [...busy, occurrence.id];
		// Optimistic: the row disappears now and comes back on failure.
		overdue = overdue.filter((item) => item.id !== occurrence.id);
		today = today.filter((item) => item.id !== occurrence.id);
		upcoming = upcoming.filter((item) => item.id !== occurrence.id);

		try {
			await completeOccurrence(occurrence.id);
			toastTone = 'success';
			toast = `“${occurrence.task.title}” concluída`;
		} catch {
			await load();
			toastTone = 'error';
			toast = `Não foi possível concluir “${occurrence.task.title}”.`;
		} finally {
			busy = busy.filter((id) => id !== occurrence.id);
		}
	}

	function openSkip(occurrence: Occurrence) {
		skipTarget = occurrence;
		skipNote = '';
		skipFields = {};
		skipError = '';
	}

	function closeSkip() {
		skipTarget = null;
		skipSaving = false;
	}

	async function confirmSkip() {
		const target = skipTarget;
		if (!target) {
			return;
		}

		const note = skipNote.trim();
		if (note.length < 3) {
			skipFields = { note: 'informe o motivo (mínimo de 3 caracteres)' };
			return;
		}

		skipSaving = true;
		skipFields = {};
		skipError = '';

		try {
			await skipOccurrence(target.id, note);
			overdue = overdue.filter((item) => item.id !== target.id);
			today = today.filter((item) => item.id !== target.id);
			upcoming = upcoming.filter((item) => item.id !== target.id);
			closeSkip();
			toastTone = 'success';
			toast = `“${target.task.title}” pulada`;
		} catch (failure) {
			if (failure instanceof ApiError) {
				skipFields = failure.fields;
				skipError = Object.keys(failure.fields).length === 0 ? failure.message : '';
			} else {
				skipError = 'Não foi possível pular a ocorrência.';
			}
		} finally {
			skipSaving = false;
		}
	}

	const isEmpty = $derived(
		!loading && !error && overdue.length === 0 && today.length === 0 && upcoming.length === 0
	);

	$effect(() => {
		if (!toast) {
			return;
		}
		const timer = setTimeout(() => (toast = ''), 4000);
		return () => clearTimeout(timer);
	});
</script>

<div class="space-y-6">
	<header>
		<p class="text-sm text-stone-500">{householdName}</p>
		<h1 class="mt-1 text-2xl font-semibold tracking-tight">Olá, {firstName}</h1>
		<p class="mt-1 text-sm text-stone-500">{todayLabel}</p>
	</header>

	{#if loading}
		<div class="space-y-3" aria-busy="true">
			<div class="h-20 animate-pulse rounded-2xl bg-white ring-1 ring-stone-200"></div>
			<div class="h-20 animate-pulse rounded-2xl bg-white ring-1 ring-stone-200"></div>
			<span class="sr-only">Carregando o dia…</span>
		</div>
	{:else if error}
		<Alert>{error}</Alert>
		<Button variant="secondary" onclick={load}>Tentar de novo</Button>
	{:else if isEmpty}
		<section class="rounded-2xl bg-white p-6 text-center ring-1 ring-stone-200">
			<p class="text-sm font-medium text-stone-700">Nenhuma tarefa para hoje.</p>
			<p class="mx-auto mt-1 max-w-sm text-xs leading-relaxed text-stone-500">
				Cadastre uma rotina e ela aparece aqui sozinha nos dias certos.
			</p>
			<a
				href="/tasks/new"
				class="mt-4 inline-flex min-h-11 items-center rounded-lg bg-indigo-600 px-4 text-sm font-medium text-white hover:bg-indigo-700"
			>
				Criar tarefa
			</a>
		</section>
	{:else}
		{#if overdue.length > 0}
			<section class="space-y-2">
				<h2 class="flex items-center gap-2 text-xs font-semibold uppercase tracking-wide text-red-600">
					Atrasadas
					<span class="rounded-full bg-red-50 px-2 py-0.5 text-red-700">{overdue.length}</span>
				</h2>
				<ul class="divide-y divide-stone-100 overflow-hidden rounded-2xl bg-white ring-1 ring-red-100">
					{#each overdue as occurrence (occurrence.id)}
						<OccurrenceRow
							{occurrence}
							showDays
							dateLabel={formatNumeric(occurrence.dueOn)}
							busy={busy.includes(occurrence.id)}
							oncomplete={complete}
							onskip={openSkip}
						/>
					{/each}
				</ul>
			</section>
		{/if}

		{#if today.length > 0}
			<section class="space-y-2">
				<h2 class="text-xs font-semibold uppercase tracking-wide text-stone-500">Hoje</h2>
				<ul class="divide-y divide-stone-100 overflow-hidden rounded-2xl bg-white ring-1 ring-stone-200">
					{#each today as occurrence (occurrence.id)}
						<OccurrenceRow
							{occurrence}
							busy={busy.includes(occurrence.id)}
							oncomplete={complete}
							onskip={openSkip}
						/>
					{/each}
				</ul>
			</section>
		{/if}

		{#if upcoming.length > 0}
			<section class="space-y-2">
				<h2 class="text-xs font-semibold uppercase tracking-wide text-stone-500">
					Próximos 7 dias
				</h2>
				<ul class="divide-y divide-stone-100 overflow-hidden rounded-2xl bg-white ring-1 ring-stone-200">
					{#each upcoming as occurrence (occurrence.id)}
						<OccurrenceRow
							{occurrence}
							dateLabel={`${formatWeekday(occurrence.dueOn)}, ${formatShort(occurrence.dueOn)}`}
							busy={busy.includes(occurrence.id)}
							oncomplete={complete}
							onskip={openSkip}
						/>
					{/each}
				</ul>
			</section>
		{/if}
	{/if}
</div>

<Dialog open={skipTarget !== null} title="Pular ocorrência" onclose={closeSkip}>
	{#if skipTarget}
		<p class="text-sm text-stone-600">
			{skipTarget.task.title} · {formatNumeric(skipTarget.dueOn)}
		</p>

		<label class="mt-4 block">
			<span class="mb-1.5 block text-sm font-medium text-stone-700">Por que está pulando?</span>
			<textarea
				rows="3"
				bind:value={skipNote}
				placeholder="Ex.: chovia, sem tempo, resolvido por fora"
				class="w-full rounded-lg border border-stone-300 bg-white px-3 py-2.5 text-sm text-stone-900 placeholder:text-stone-400 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
				aria-invalid={skipFields.note ? 'true' : undefined}
			></textarea>
			{#if skipFields.note}
				<span class="mt-1 block text-xs text-red-600">{skipFields.note}</span>
			{/if}
		</label>

		{#if skipError}
			<Alert>{skipError}</Alert>
		{/if}

		<div class="mt-5 flex justify-end gap-2">
			<Button variant="secondary" onclick={closeSkip}>Cancelar</Button>
			<Button loading={skipSaving} onclick={confirmSkip}>Pular</Button>
		</div>
	{/if}
</Dialog>

{#if toast}
	<div class="pointer-events-none fixed inset-x-0 bottom-20 z-20 mx-auto max-w-md px-4 md:bottom-6">
		<p
			role="status"
			class="rounded-xl px-4 py-3 text-sm shadow-lg ring-1 {toastTone === 'success'
				? 'bg-emerald-50 text-emerald-800 ring-emerald-200'
				: 'bg-red-50 text-red-800 ring-red-200'}"
		>
			{toast}
		</p>
	</div>
{/if}
