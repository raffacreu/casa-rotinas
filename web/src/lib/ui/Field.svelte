<script lang="ts">
	import type { FullAutoFill } from 'svelte/elements';

	type Props = {
		label: string;
		name: string;
		type?: string;
		value?: string;
		error?: string;
		hint?: string;
		autocomplete?: FullAutoFill;
		placeholder?: string;
		required?: boolean;
		disabled?: boolean;
	};

	let {
		label,
		name,
		type = 'text',
		value = $bindable(''),
		error,
		hint,
		autocomplete,
		placeholder,
		required = true,
		disabled = false
	}: Props = $props();
</script>

<label class="block">
	<span class="mb-1.5 block text-sm font-medium text-stone-700">{label}</span>
	<input
		{name}
		{type}
		{autocomplete}
		{placeholder}
		{required}
		{disabled}
		bind:value
		aria-invalid={error ? 'true' : undefined}
		aria-describedby={error ? `${name}-error` : undefined}
		class="min-h-11 w-full rounded-lg border border-stone-300 bg-white px-3 py-2.5 text-sm text-stone-900 placeholder:text-stone-400 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-200 disabled:bg-stone-100"
	/>
	{#if hint && !error}
		<span class="mt-1 block text-xs text-stone-500">{hint}</span>
	{/if}
	{#if error}
		<span id="{name}-error" class="mt-1 block text-xs text-red-600">{error}</span>
	{/if}
</label>