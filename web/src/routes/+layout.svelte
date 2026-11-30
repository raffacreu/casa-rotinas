<script lang="ts">
	import '../app.css';
	import { onMount, type Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { setupStatus } from '$lib/api/auth';
	import { session } from '$lib/session.svelte';

	let { children }: { children: Snippet } = $props();

	const PUBLIC_PREFIXES = ['/login', '/setup', '/invite'];
	let ready = $state(false);

	const isPublic = $derived(PUBLIC_PREFIXES.some((prefix) => page.url.pathname.startsWith(prefix)));
	const showShell = $derived(ready && session.current !== null && !isPublic);

	type NavItem = { href: string; label: string; soon?: string };

	const navItems: NavItem[] = [
		{ href: '/', label: 'Hoje' },
		{ href: '/tasks', label: 'Tarefas', soon: 'M1' },
		{ href: '/shopping', label: 'Compras', soon: 'M2' },
		{ href: '/settings', label: 'Ajustes' }
	];

	function isActive(href: string): boolean {
		return href === '/' ? page.url.pathname === '/' : page.url.pathname.startsWith(href);
	}

	onMount(async () => {
		await session.load();

		if (!session.current && !isPublic) {
			const status = await setupStatus().catch(() => ({ needs_setup: false }));
			await goto(status.needs_setup ? '/setup' : '/login', { replaceState: true });
		} else if (session.current && page.url.pathname === '/setup') {
			await goto('/', { replaceState: true });
		}

		ready = true;
	});
</script>

{#if !ready}
	<div class="grid min-h-dvh place-items-center text-sm text-stone-500">Carregando…</div>
{:else if showShell}
	<div class="min-h-dvh bg-stone-50 pb-20 md:pb-0">
		<header class="hidden border-b border-stone-200 bg-white md:block">
			<div class="mx-auto flex max-w-3xl items-center gap-8 px-6 py-3">
				<a href="/" class="font-semibold tracking-tight">casa-rotinas</a>

				<nav class="flex items-center gap-1" aria-label="Principal">
					{#each navItems as item}
						{#if item.soon}
							<span
								class="cursor-not-allowed rounded-md px-3 py-1.5 text-sm text-stone-400"
								title="Disponível no {item.soon}"
							>
								{item.label}
							</span>
						{:else}
							<a
								href={item.href}
								class="rounded-md px-3 py-1.5 text-sm {isActive(item.href)
									? 'bg-stone-100 font-medium text-stone-900'
									: 'text-stone-600 hover:bg-stone-50'}"
							>
								{item.label}
							</a>
						{/if}
					{/each}
				</nav>

				<div class="ml-auto truncate text-sm text-stone-500">
					{session.current?.user.display_name}
				</div>
			</div>
		</header>

		<main class="mx-auto max-w-3xl px-4 py-6 md:px-6 md:py-10">
			{@render children()}
		</main>

		<nav
			class="fixed inset-x-0 bottom-0 z-10 grid grid-cols-4 border-t border-stone-200 bg-white pb-[env(safe-area-inset-bottom)] md:hidden"
			aria-label="Principal"
		>
			{#each navItems as item}
				{#if item.soon}
					<span
						class="flex min-h-14 flex-col items-center justify-center gap-0.5 text-[11px] text-stone-300"
						title="Disponível no {item.soon}"
					>
						{item.label}
					</span>
				{:else}
					<a
						href={item.href}
						class="flex min-h-14 flex-col items-center justify-center gap-0.5 text-[11px] {isActive(
							item.href
						)
							? 'font-medium text-indigo-600'
							: 'text-stone-500'}"
					>
						{item.label}
					</a>
				{/if}
			{/each}
		</nav>
	</div>
{:else}
	{@render children()}
{/if}