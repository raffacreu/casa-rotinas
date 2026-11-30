<script lang="ts">
	import { CATEGORY_LABELS } from '$lib/api/tasks';
	import type { Occurrence } from '$lib/api/occurrences';

	type Props = {
		occurrence: Occurrence;
		/** Badge with how many days the occurrence is late. */
		showDays?: boolean;
		/** Optional date chip, so repeated overdue rows are distinguishable. */
		dateLabel?: string | null;
		busy?: boolean;
		oncomplete: (occurrence: Occurrence) => void;
		/** When provided, renders a secondary action that opens the skip dialog. */
		onskip?: (occurrence: Occurrence) => void;
	};

	let {
		occurrence,
		showDays = false,
		dateLabel = null,
		busy = false,
		oncomplete,
		onskip
	}: Props = $props();

	const assigneeName = $derived(occurrence.task.assignee?.displayName.split(' ')[0] ?? '');
</script>

<li class="flex items-center gap-2 px-2 py-1">
	<button
		type="button"
		class="grid size-11 shrink-0 place-items-center rounded-full border border-stone-300 text-stone-400 transition-colors hover:border-emerald-500 hover:text-emerald-600 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-600 disabled:opacity-40"
		aria-label="Concluir {occurrence.task.title}"
		disabled={busy}
		onclick={() => oncomplete(occurrence)}
	>
		<svg viewBox="0 0 20 20" fill="currentColor" class="size-5" aria-hidden="true">
			<path
				fill-rule="evenodd"
				d="M16.7 5.3a1 1 0 0 1 0 1.4l-7.5 7.5a1 1 0 0 1-1.4 0L3.3 9.7a1 1 0 1 1 1.4-1.4l3.8 3.8 6.8-6.8a1 1 0 0 1 1.4 0Z"
				clip-rule="evenodd"
			/>
		</svg>
	</button>

	<a href="/tasks/{occurrence.task.id}" class="min-w-0 flex-1 py-2.5">
		<span class="block truncate text-sm font-medium text-stone-900">{occurrence.task.title}</span>
		<span class="mt-1 flex flex-wrap items-center gap-x-1.5 gap-y-1 text-xs text-stone-500">
			{#if dateLabel}
				<span class="font-medium text-stone-600">{dateLabel}</span>
			{/if}
			<span class="rounded bg-stone-100 px-1.5 py-0.5 text-stone-600">
				{CATEGORY_LABELS[occurrence.task.category]}
			</span>
			{#if occurrence.task.subject}
				<span>{occurrence.task.subject.name}</span>
			{/if}
			{#if assigneeName}
				<span>· {assigneeName}</span>
			{/if}
			{#if occurrence.task.dueTime}
				<span>· {occurrence.task.dueTime}</span>
			{/if}
		</span>
	</a>

	{#if showDays && occurrence.daysOverdue > 0}
		<span class="shrink-0 rounded-full bg-red-50 px-2 py-1 text-xs font-medium text-red-700">
			{occurrence.daysOverdue}
			{occurrence.daysOverdue === 1 ? 'dia' : 'dias'}
		</span>
	{/if}

	{#if onskip}
		<button
			type="button"
			class="grid size-11 shrink-0 place-items-center rounded-full text-stone-400 transition-colors hover:bg-stone-100 hover:text-stone-600 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600"
			aria-label="Pular {occurrence.task.title}"
			onclick={() => onskip(occurrence)}
		>
			<svg viewBox="0 0 20 20" fill="currentColor" class="size-5" aria-hidden="true">
				<circle cx="4" cy="10" r="1.6" />
				<circle cx="10" cy="10" r="1.6" />
				<circle cx="16" cy="10" r="1.6" />
			</svg>
		</button>
	{/if}
</li>
