<script lang="ts">
  import { onMount } from 'svelte';
  import { guessLang } from '../lib/catalogue';
  import { t } from '../lib/i18n';
  import { parseEntry } from '../lib/list';
  import { errorMessage } from '../lib/pb';
  import {
    addShared,
    openShared,
    removeShared,
    saveGuestName,
    savedGuestName,
    tickShared,
    type SharedItem,
    type SharedList,
  } from '../lib/shares';

  // A list someone shared with a guest: no account, only the link. It looks
  // again every so often, since a guest gets no live updates. A link can let
  // the guest add too: then they give a name first, so the household sees who
  // added what, and they can take off what they added themselves.
  let { token }: { token: string } = $props();

  const lang = guessLang(navigator.languages ?? [navigator.language]);
  let list = $state<SharedList | null>(null);
  let error = $state('');
  let guest = $state(savedGuestName());
  let nameDraft = $state('');
  let entry = $state('');
  let adding = $state(false);

  const open = $derived(list?.items.filter((i) => !i.checked) ?? []);
  const bought = $derived(list?.items.filter((i) => i.checked) ?? []);
  const until = $derived.by(() => {
    const at = list?.expires ? new Date(list.expires.replace(' ', 'T')) : null;
    if (!at || isNaN(at.getTime())) return '';
    const date = new Intl.DateTimeFormat(undefined, { day: 'numeric', month: 'long' }).format(at);
    return t('shared.until', { date });
  });

  async function load() {
    try {
      list = await openShared(token, lang);
      error = '';
    } catch (err) {
      error = (err as { status?: number }).status === 404 ? t('shared.gone') : errorMessage(err);
    }
  }

  async function tick(item: SharedItem) {
    if (!list?.can_tick) return;
    item.checked = !item.checked;
    try {
      await tickShared(token, item.id, item.checked);
    } catch (err) {
      item.checked = !item.checked;
      error = errorMessage(err);
    }
  }

  function setName(e: SubmitEvent) {
    e.preventDefault();
    const name = nameDraft.trim().replace(/\s+/g, ' ');
    if (!name) return;
    guest = name;
    saveGuestName(name);
  }

  function changeName() {
    nameDraft = guest;
    guest = '';
  }

  async function add(e: SubmitEvent) {
    e.preventDefault();
    const { name, quantity } = parseEntry(entry);
    if (!name || adding) return;
    adding = true;
    try {
      await addShared(token, { name, quantity, guest, lang });
      entry = '';
      error = '';
      await load();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      adding = false;
    }
  }

  async function remove(item: SharedItem) {
    if (!list) return;
    const was = list.items;
    list.items = was.filter((i) => i.id !== item.id);
    try {
      await removeShared(token, item.id);
    } catch (err) {
      list.items = was;
      error = errorMessage(err);
    }
  }

  onMount(() => {
    load();
    const timer = setInterval(load, 20_000);
    const onVisible = () => document.visibilityState === 'visible' && load();
    document.addEventListener('visibilitychange', onVisible);
    return () => {
      clearInterval(timer);
      document.removeEventListener('visibilitychange', onVisible);
    };
  });
</script>

<main class="mx-auto flex min-h-dvh max-w-md flex-col gap-4 px-4 pt-6 pb-10">
  {#if error}
    <p class="text-center" role="alert">{error}</p>
  {/if}
  {#if list}
    <header>
      <p class="text-sm text-zinc-500 dark:text-zinc-400">{t('shared.by')}</p>
      <h1 class="text-2xl font-bold tracking-tight">{list.name}</h1>
    </header>
    {#if list.can_edit}
      {#if guest}
        <form class="flex flex-col gap-1" onsubmit={add}>
          <div class="flex gap-2">
            <input
              bind:value={entry}
              placeholder={t('list.add')}
              aria-label={t('list.add')}
              autocomplete="off"
              maxlength="120"
            />
            <button class="btn-primary" disabled={adding || !entry.trim()}
              >{t('list.add.button')}</button
            >
          </div>
          <button
            type="button"
            class="self-start text-sm text-zinc-500 underline dark:text-zinc-400"
            onclick={changeName}>{t('shared.who.change', { name: guest })}</button
          >
        </form>
      {:else}
        <form class="card flex flex-col gap-3" onsubmit={setName}>
          <label>
            {t('shared.who')}
            <input
              bind:value={nameDraft}
              placeholder={t('shared.who.placeholder')}
              autocomplete="given-name"
              maxlength="30"
              required
            />
          </label>
          <p class="text-sm text-zinc-500 dark:text-zinc-400">{t('shared.who.hint')}</p>
          <button class="btn-primary" disabled={!nameDraft.trim()}>{t('people.done')}</button>
        </form>
      {/if}
    {/if}
    {#if open.length}
      <ul class="card divide-y divide-zinc-100 p-0 dark:divide-zinc-800">
        {#each open as item (item.id)}
          {@render row(item)}
        {/each}
      </ul>
    {:else}
      <p class="text-center text-zinc-500">{t('list.empty.title')}</p>
    {/if}
    {#if bought.length}
      <h2 class="font-semibold">{t('shared.bought')}</h2>
      <ul class="card divide-y divide-zinc-100 p-0 opacity-70 dark:divide-zinc-800">
        {#each bought as item (item.id)}
          {@render row(item)}
        {/each}
      </ul>
    {/if}
    {#if until}
      <p class="text-center text-sm text-zinc-500 dark:text-zinc-400">{until}</p>
    {/if}
  {/if}
</main>

{#snippet row(item: SharedItem)}
  <li class="flex items-center gap-3 px-4 py-3">
    {#if list?.can_tick}
      <input
        type="checkbox"
        class="size-6 shrink-0 accent-brand-600"
        checked={item.checked}
        onchange={() => tick(item)}
        aria-label={t('list.tick', { name: item.name })}
      />
    {/if}
    <span class="flex min-w-0 flex-1 flex-col">
      <span class="font-medium {item.checked ? 'line-through' : ''}"
        >{item.name}
        {#if item.quantity}<span class="text-sm text-zinc-500"> · {item.quantity}</span>{/if}</span
      >
      {#if item.note}<span class="truncate text-sm text-zinc-500">{item.note}</span>{/if}
    </span>
    {#if item.guest}
      <span class="shrink-0 text-xs text-zinc-400">{item.guest}</span>
    {/if}
    {#if item.mine && list?.can_edit}
      <button
        class="-mr-2 shrink-0 rounded-full p-2 text-xl leading-none text-zinc-400 hover:text-red-600"
        onclick={() => remove(item)}
        aria-label={t('shared.remove', { name: item.name })}
        title={t('shared.remove', { name: item.name })}>×</button
      >
    {/if}
  </li>
{/snippet}
