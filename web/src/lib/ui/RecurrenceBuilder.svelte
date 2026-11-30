<script lang="ts">
	import { untrack } from 'svelte';
	import {
		buildRrule,
		humanize,
		parseRrule,
		WEEKDAYS,
		WEEKDAY_LABELS,
		weekdayOf,
		type EndCondition,
		type Recurrence,
		type Weekday
	} from '$lib/rrule';

	type Props = {
		/** Stored RRULE body; empty means the task does not repeat. */
		rrule?: string;
		/** First occurrence date, used to pre-fill weekday and day of month. */
		dtstart?: string;
		error?: string;
	};

	let { rrule = $bindable(''), dtstart = '', error }: Props = $props();

	const initial = parseRrule(rrule);

	let mode = $state<'none' | 'DAILY' | 'WEEKLY' | 'MONTHLY' | 'YEARLY'>(initial?.freq ?? 'none');
	let interval = $state(initial?.interval ?? 1);
	let byweekday = $state<Weekday[]>(initial?.freq === 'WEEKLY' ? [...initial.byweekday] : []);
	let bymonthday = $state(
		initial?.freq === 'MONTHLY' ? initial.bymonthday : dayOfMonth(untrack(() => dtstart))
	);
	let endType = $state<EndCondition['type']>(initial?.end.type ?? 'never');
	let endDate = $state(initial?.end.type === 'until' ? initial.end.date : '');
	let endCount = $state(initial?.end.type === 'count' ? initial.end.count : 10);

	const MODES = [
		{ value: 'none', label: 'Não repete' },
		{ value: 'DAILY', label: 'Diário' },
		{ value: 'WEEKLY', label: 'Semanal' },
		{ value: 'MONTHLY', label: 'Mensal' },
		{ value: 'YEARLY', label: 'Anual' }
	] as const;

	function dayOfMonth(date: string): number {
		if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) {
			return 1;
		}
		return Number(date.slice(8, 10));
	}

	function weekdayOrFallback(date: string): Weekday {
		return /^\d{4}-\d{2}-\d{2}$/.test(date) ? weekdayOf(date) : 'MO';
	}

	function selectMode(next: (typeof MODES)[number]['value']): void {
		mode = next;
		if (next === 'WEEKLY' && byweekday.length === 0) {
			byweekday = [weekdayOrFallback(dtstart)];
		}
		sync();
	}

	function toggleWeekday(day: Weekday): void {
		byweekday = byweekday.includes(day)
			? byweekday.filter((value) => value !== day)
			: [...byweekday, day];
		sync();
	}

	function positiveNumber(event: Event, fallback: number): number {
		const value = Number((event.currentTarget as HTMLInputElement).value);
		return Number.isFinite(value) && value >= 1 ? Math.round(value) : fallback;
	}

	function sync(): void {
		if (mode === 'none') {
			rrule = '';
			return;
		}

		const end: EndCondition =
			endType === 'until'
				? { type: 'until', date: endDate }
				: endType === 'count'
					? { type: 'count', count: Math.max(1, endCount) }
					: { type: 'never' };

		let recurrence: Recurrence;
		switch (mode) {
			case 'DAILY':
				recurrence = { freq: 'DAILY', interval, end };
				break;
			case 'WEEKLY':
				recurrence = {
					freq: 'WEEKLY',
					interval,
					byweekday: byweekday.length > 0 ? byweekday : [weekdayOrFallback(dtstart)],
					end
				};
				break;
			case 'MONTHLY':
				recurrence = { freq: 'MONTHLY', interval, bymonthday, end };
				break;
			case 'YEARLY':
				recurrence = { freq: 'YEARLY', interval, end };
				break;
		}

		rrule = buildRrule(recurrence);
	}

	const pill =
		'inline-flex min-h-11 items-center justify-center rounded-lg px-3 text-sm font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600';
</script>

<fieldset class="space-y-4">
	<legend class="mb-1.5 block text-sm font-medium text-stone-700">Repetição</legend>

	<div class="flex flex-wrap gap-2" role="group" aria-label="Frequência">
		{#each MODES as option (option.value)}
			<button
				type="button"
				class="{pill} {mode === option.value
					? 'bg-indigo-600 text-white'
					: 'bg-white text-stone-700 ring-1 ring-stone-300 hover:bg-stone-50'}"
				aria-pressed={mode === option.value}
				onclick={() => selectMode(option.value)}
			>
				{option.label}
			</button>
		{/each}
	</div>

	{#if mode === 'WEEKLY'}
		<div>
			<span class="mb-1.5 block text-sm font-medium text-stone-700">Dias da semana</span>
			<div class="flex flex-wrap gap-1.5">
				{#each WEEKDAYS as day (day)}
					<label class="cursor-pointer">
						<input
							type="checkbox"
							class="peer sr-only"
							checked={byweekday.includes(day)}
							onchange={() => toggleWeekday(day)}
						/>
						<span
							class="inline-flex min-h-11 min-w-11 items-center justify-center rounded-lg text-sm ring-1 ring-stone-300 peer-checked:bg-indigo-600 peer-checked:text-white peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-indigo-600"
						>
							{WEEKDAY_LABELS[day]}
						</span>
					</label>
				{/each}
			</div>
		</div>
	{/if}

	{#if mode === 'DAILY'}
		<label class="flex flex-wrap items-center gap-2 text-sm text-stone-700">
			Repetir a cada
			<input
				type="number"
				min="1"
				max="365"
				class="min-h-11 w-20 rounded-lg border border-stone-300 bg-white px-3 text-sm focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
				value={interval}
				oninput={(event) => {
					interval = positiveNumber(event, 1);
					sync();
				}}
			/>
			dias
		</label>
	{/if}

	{#if mode === 'WEEKLY' || mode === 'MONTHLY' || mode === 'YEARLY'}
		<label class="flex flex-wrap items-center gap-2 text-sm text-stone-700">
			A cada
			<input
				type="number"
				min="1"
				max="52"
				class="min-h-11 w-20 rounded-lg border border-stone-300 bg-white px-3 text-sm focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
				value={interval}
				oninput={(event) => {
					interval = positiveNumber(event, 1);
					sync();
				}}
			/>
			{mode === 'WEEKLY' ? 'semanas' : mode === 'MONTHLY' ? 'meses' : 'anos'}
		</label>
	{/if}

	{#if mode === 'MONTHLY'}
		<label class="flex flex-wrap items-center gap-2 text-sm text-stone-700">
			No dia
			<input
				type="number"
				min="1"
				max="31"
				class="min-h-11 w-20 rounded-lg border border-stone-300 bg-white px-3 text-sm focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
				value={bymonthday}
				oninput={(event) => {
					bymonthday = Math.min(31, positiveNumber(event, 1));
					sync();
				}}
			/>
			do mês
		</label>
	{/if}

	{#if mode !== 'none'}
		<div class="space-y-2">
			<label class="block text-sm text-stone-700">
				<span class="mb-1.5 block font-medium">Termina</span>
				<select
					class="min-h-11 w-full rounded-lg border border-stone-300 bg-white px-3 text-sm focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
					value={endType}
					onchange={(event) => {
						endType = (event.currentTarget as HTMLSelectElement).value as EndCondition['type'];
						sync();
					}}
				>
					<option value="never">nunca</option>
					<option value="until">em uma data</option>
					<option value="count">após um número de vezes</option>
				</select>
			</label>

			{#if endType === 'until'}
				<label class="block text-sm text-stone-700">
					<span class="mb-1.5 block font-medium">Data final</span>
					<input
						type="date"
						required
						class="min-h-11 w-full rounded-lg border border-stone-300 bg-white px-3 text-sm focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
						value={endDate}
						oninput={(event) => {
							endDate = (event.currentTarget as HTMLInputElement).value;
							sync();
						}}
					/>
				</label>
			{:else if endType === 'count'}
				<label class="flex flex-wrap items-center gap-2 text-sm text-stone-700">
					Repetir
					<input
						type="number"
						min="1"
						max="366"
						class="min-h-11 w-20 rounded-lg border border-stone-300 bg-white px-3 text-sm focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200"
						value={endCount}
						oninput={(event) => {
							endCount = positiveNumber(event, 1);
							sync();
						}}
					/>
					vezes
				</label>
			{/if}
		</div>
	{/if}

	<p class="text-xs text-stone-500" aria-live="polite">{humanize(rrule)}</p>

	{#if error}
		<p class="text-xs text-red-600" role="alert">{error}</p>
	{/if}
</fieldset>
