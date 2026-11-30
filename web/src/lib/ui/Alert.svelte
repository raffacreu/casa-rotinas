<script lang="ts">
	import type { Snippet } from 'svelte';

	type Props = {
		tone?: 'error' | 'info' | 'success';
		children: Snippet;
	};

	let { tone = 'error', children }: Props = $props();

	const tones = {
		error: 'bg-red-50 text-red-700 ring-red-200',
		info: 'bg-indigo-50 text-indigo-700 ring-indigo-200',
		success: 'bg-emerald-50 text-emerald-700 ring-emerald-200'
	};
</script>

<p role={tone === 'error' ? 'alert' : 'status'} class="rounded-lg px-3 py-2 text-sm ring-1 {tones[tone]}">
	{@render children()}
</p>