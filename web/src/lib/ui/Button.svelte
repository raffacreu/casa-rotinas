<script lang="ts">
	import type { Snippet } from 'svelte';

	type Props = {
		variant?: 'primary' | 'secondary' | 'ghost';
		type?: 'button' | 'submit';
		disabled?: boolean;
		loading?: boolean;
		full?: boolean;
		onclick?: (event: MouseEvent) => void;
		children: Snippet;
	};

	let {
		variant = 'primary',
		type = 'button',
		disabled = false,
		loading = false,
		full = false,
		onclick,
		children
	}: Props = $props();

	const base =
		'inline-flex min-h-11 items-center justify-center gap-2 rounded-lg px-4 py-2.5 text-sm font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600 disabled:cursor-not-allowed disabled:opacity-50';

	const variants = {
		primary: 'bg-indigo-600 text-white hover:bg-indigo-700',
		secondary: 'bg-white text-stone-700 ring-1 ring-stone-300 hover:bg-stone-50',
		ghost: 'text-stone-600 hover:bg-stone-100'
	};
</script>

<button
	type={type}
	class="{base} {variants[variant]} {full ? 'w-full' : ''}"
	{disabled}
	{onclick}
	aria-busy={loading ? 'true' : undefined}
>
	{#if loading}
		<span class="size-4 animate-spin rounded-full border-2 border-current border-t-transparent"></span>
	{/if}
	{@render children()}
</button>