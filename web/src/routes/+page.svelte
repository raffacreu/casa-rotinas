<script lang="ts">
	import { session } from '$lib/session.svelte';

	const firstName = $derived(session.current?.user.display_name.split(' ')[0] ?? '');
	const household = $derived(session.current?.household);
</script>

<div class="space-y-6">
	<header>
		<p class="text-sm text-stone-500">{household?.name}</p>
		<h1 class="mt-1 text-2xl font-semibold tracking-tight">Olá, {firstName}</h1>
	</header>

	<section class="rounded-2xl bg-white p-6 ring-1 ring-stone-200">
		<h2 class="text-sm font-semibold text-stone-700">Hoje</h2>

		<div class="flex flex-col items-center gap-3 py-10 text-center">
			<p class="text-sm text-stone-600">Nada por aqui ainda.</p>
			<p class="max-w-sm text-xs leading-relaxed text-stone-400">
				As tarefas recorrentes chegam no próximo marco (M1). Por enquanto, convide a outra pessoa
				da casa em Ajustes.
			</p>
			<a
				href="/settings"
				class="mt-2 inline-flex min-h-11 items-center rounded-lg bg-indigo-600 px-4 text-sm font-medium text-white hover:bg-indigo-700"
			>
				Abrir Ajustes
			</a>
		</div>
	</section>
</div>