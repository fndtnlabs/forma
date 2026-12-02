<script lang="ts">
	import { fade, slide } from 'svelte/transition';
	import { flip } from 'svelte/animate';
	import Avatar from './Avatar.svelte';
	import Card from './Card.svelte';

	interface Task {
		id: number;
		title: string;
		done: boolean;
		tags: string[];
		notes?: string;
	}

	let { owner, tasks = [], onsave }: { owner: string; tasks?: Task[]; onsave?: (all: Task[]) => void } = $props();

	const filters = ['all', 'open', 'done'] as const;
	let filter = $state<(typeof filters)[number]>('all');
	let draft = $state('');
	let editing = $state<number | null>(null);
	let input: HTMLInputElement | undefined = $state();

	const visible = $derived(
		tasks.filter((task) => (filter === 'all' ? true : filter === 'done' ? task.done : !task.done))
	);
	const ratio = $derived(tasks.length > 0 ? tasks.filter((task) => task.done).length / tasks.length : 0);

	$effect(() => {
		if (editing !== null) input?.focus();
	});

	async function loadStats(name: string): Promise<{ opened: number; closed: number }> {
		const response = await fetch(`/api/stats/${encodeURIComponent(name)}`);
		if (!response.ok) throw new Error(`stats failed: ${response.status}`);
		return response.json();
	}

	function add(event: SubmitEvent) {
		event.preventDefault();
		const title = draft.trim();
		if (title.length < 1) return;
		tasks = [...tasks, { id: Date.now(), title, done: false, tags: title.match(/#\w+/g) ?? [] }];
		draft = '';
		onsave?.(tasks);
	}

	function toggle(task: Task) {
		task.done = !task.done;
		onsave?.(tasks);
	}
</script>

<svelte:head>
	<title>{owner}'s tasks ({visible.length})</title>
	<meta name="description" content="Tasks for {owner}" />
</svelte:head>

<svelte:window onkeydown={(event) => event.key === 'Escape' && (editing = null)} />

{#snippet badge(label: string, tone = 'neutral')}
	<span class="badge badge-{tone}">{label}</span>
{/snippet}

<section class="tasks" class:empty={tasks.length === 0} style:--progress="{Math.round(ratio * 100)}%">
	<header>
		<Avatar name={owner} size={32} />
		<h1>{owner}</h1>
		{@render badge(`${Math.round(ratio * 100)}% done`, ratio === 1 ? 'success' : 'neutral')}
	</header>

	<form onsubmit={add}>
		<label for="draft">New task</label>
		<input id="draft" bind:value={draft} placeholder="Write a task, add #tags" autocomplete="off" />
		<button type="submit" disabled={!draft.trim()}>Add</button>
	</form>

	<nav aria-label="Filter">
		{#each filters as option (option)}
			<button class:active={filter === option} onclick={() => (filter = option)}>{option}</button>
		{/each}
	</nav>

	{#if visible.length === 0}
		<p class="hint" transition:fade>Nothing to show &mdash; try another filter.</p>
	{:else if visible.length > 50}
		<p class="hint">Showing {visible.length} tasks; consider archiving some.</p>
	{:else}
		<ul>
			{#each visible as task, index (task.id)}
				{@const label = `${index + 1}. ${task.title}`}
				<li animate:flip={{ duration: 200 }} in:slide out:fade={{ duration: 120 }}>
					{#if editing === task.id}
						<input bind:this={input} bind:value={task.title} onblur={() => (editing = null)} />
					{:else}
						<input type="checkbox" checked={task.done} onchange={() => toggle(task)} />
						<span class:done={task.done}>{label}</span>
						<button type="button" onclick={() => (editing = task.id)}>Edit</button>
					{/if}
					{#each task.tags as tag}
						{@render badge(tag)}
					{/each}
					{#if task.notes}
						<div class="notes">{@html task.notes}</div>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}

	{#key owner}
		<Card title="Statistics" {owner}>
			{#await loadStats(owner)}
				<p>Loading statistics&hellip;</p>
			{:then stats}
				<dl>
					<dt>Opened</dt>
					<dd>{stats.opened}</dd>
					<dt>Closed</dt>
					<dd>{stats.closed}</dd>
				</dl>
			{:catch error}
				<p class="error">{error.message}</p>
			{/await}
			{#snippet footer()}
				<small>Updated {new Date().toLocaleTimeString()}</small>
			{/snippet}
		</Card>
	{/key}
</section>

<style>
	.tasks {
		display: grid;
		gap: 1rem;
		max-width: 40rem;
		margin: 0 auto;
	}

	.tasks.empty {
		opacity: 0.8;
	}

	header {
		display: flex;
		align-items: center;
		gap: 0.5rem;
	}

	nav button.active {
		font-weight: 600;
		border-bottom: 2px solid currentColor;
	}

	ul {
		list-style: none;
		padding: 0;
	}

	li {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		padding: 0.25rem 0;
	}

	.done {
		text-decoration: line-through;
		color: #777;
	}

	.hint,
	.error {
		font-style: italic;
	}

	.error {
		color: crimson;
	}

	:global(.badge) {
		border-radius: 999px;
		padding: 0 0.5rem;
		font-size: 0.75rem;
	}

	:global(.badge-success) {
		background: #d1fadf;
	}
</style>
