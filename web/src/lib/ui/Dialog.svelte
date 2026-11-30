<script lang="ts">
	import type { Snippet } from 'svelte';

	type Props = {
		open: boolean;
		title: string;
		/** Called when the member closes the dialog (Esc, backdrop or a button). */
		onclose: () => void;
		children: Snippet;
	};

	let { open, title, onclose, children }: Props = $props();

	let dialog = $state<HTMLDialogElement | null>(null);

	// The native element gives focus trapping, Esc handling and a backdrop for
	// free (AGENTS.md R16); only the open state needs syncing.
	$effect(() => {
		const element = dialog;
		if (!element) {
			return;
		}
		if (open && !element.open) {
			element.showModal();
		} else if (!open && element.open) {
			element.close();
		}
	});
</script>

<dialog
	bind:this={dialog}
	aria-label={title}
	onclose={onclose}
	class="m-auto w-[calc(100%-2rem)] max-w-md rounded-2xl bg-white p-0 shadow-xl backdrop:bg-stone-900/40"
>
	<div class="p-5">
		<h2 class="text-base font-semibold text-stone-900">{title}</h2>
		<div class="mt-3">
			{@render children()}
		</div>
	</div>
</dialog>
