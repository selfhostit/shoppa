<script lang="ts">
  import { onMount } from 'svelte';
  import {
    bySection,
    genericName,
    guessLang,
    sectionLabel,
    suggest,
    type Generic,
    type Section,
  } from '../lib/catalogue';
  import { GuestLook } from '../lib/guest';
  import { t, tn } from '../lib/i18n';
  import { GROCERIES, kindIcon } from '../lib/kinds';
  import { itemKey, parseEntry, splitEntries } from '../lib/list';
  import { errorMessage, pb } from '../lib/pb';
  import { productLine, productName } from '../lib/products';
  import {
    addShared,
    asProduct,
    editShared,
    lookupShared,
    openShared,
    removeShared,
    saveGuestName,
    savedGuestName,
    searchShared,
    sharedCatalogue,
    tickShared,
    type SharedItem,
    type SharedList,
    type SharedProduct,
  } from '../lib/shares';
  import Glyph from './Glyph.svelte';
  import GuestItemSheet from './GuestItemSheet.svelte';
  import GuestScanSheet from './GuestScanSheet.svelte';
  import Thumb from './Thumb.svelte';

  // A list someone shared with a guest: no account, only the link. It shows
  // the list as the household sees it, grouped by section with icons and
  // photos, and looks again every so often, since a guest gets no live
  // updates. A link can let the guest add too: they give a name first, so the
  // household sees who added what, then add as the household does (suggestions,
  // products, a barcode), and change or take off what they added themselves.
  let { token }: { token: string } = $props();

  const lang = guessLang(navigator.languages ?? [navigator.language]);
  let list = $state<SharedList | null>(null);
  let look = $state<GuestLook | null>(null);
  let error = $state('');
  let guest = $state(savedGuestName());
  let nameDraft = $state('');
  let text = $state('');
  let adding = $state(false);
  let scanning = $state(false);
  let editing = $state<SharedItem | null>(null);
  let input = $state<HTMLInputElement>();

  const open = $derived(list?.items.filter((i) => !i.checked) ?? []);
  const bought = $derived(list?.items.filter((i) => i.checked) ?? []);
  // grouped by section in aisle order once the catalogue is in, all in one before
  const inSections = (items: SharedItem[]) =>
    look
      ? bySection(items, look.sections, (i) => look!.sectionOf(i))
      : [{ section: undefined, items }];
  const groups = $derived(inSections(open));
  const boughtGroups = $derived(inSections(bought));

  const canAdd = $derived(!!list?.can_edit && !!guest);
  // products and barcodes are for groceries
  const groceries = $derived((look?.kind ?? list?.kind ?? GROCERIES) === GROCERIES);
  const entries = $derived(splitEntries(text));
  const many = $derived(entries.length > 1);
  const typed = $derived(parseEntry(many ? '' : text));
  const suggestions = $derived(look ? suggest(look.generics, typed.name, lang) : []);
  const onList = $derived(new Set(open.map((i) => i.generic).filter(Boolean)));
  const onListProducts = $derived(new Set(open.map((i) => i.product?.id).filter(Boolean)));
  const typedIsGeneric = $derived(
    suggestions.some((g) => itemKey(nameOfGeneric(g)) === itemKey(typed.name)),
  );

  // products for what is typed, fetched a moment after typing stops
  let found = $state<SharedProduct[]>([]);
  $effect(() => {
    const q = typed.name;
    if (q.length < 2 || !groceries || !canAdd) {
      found = [];
      return;
    }
    const timer = setTimeout(async () => (found = await searchShared(token, q, lang)), 250);
    return () => clearTimeout(timer);
  });

  const until = $derived.by(() => {
    const at = list?.expires ? new Date(list.expires.replace(' ', 'T')) : null;
    if (!at || isNaN(at.getTime())) return '';
    const date = new Intl.DateTimeFormat(undefined, { day: 'numeric', month: 'long' }).format(at);
    return t('shared.until', { date });
  });

  const nameOfGeneric = (g: Generic) => genericName(g, lang);

  const iconOf = (item: SharedItem) => look?.iconOf(item) ?? 'package';

  async function load() {
    try {
      list = await openShared(token, lang);
      error = '';
    } catch (err) {
      error = (err as { status?: number }).status === 404 ? t('shared.gone') : errorMessage(err);
    }
  }

  /** The catalogue, once: the list shows without it, just not in sections. */
  async function loadLook() {
    try {
      const [catalogue, sections] = await Promise.all([
        sharedCatalogue(token),
        pb.send<Section[]>('/api/app/sections', {}),
      ]);
      look = new GuestLook(catalogue, sections, lang);
    } catch {
      look = null;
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

  /** Puts one thing on the list; the error, or ''. */
  async function put(what: {
    name?: string;
    generic?: string;
    product?: string;
    quantity?: string;
  }): Promise<string> {
    try {
      await addShared(token, { quantity: '', ...what, guest, lang });
      return '';
    } catch (err) {
      return errorMessage(err);
    }
  }

  async function addThis(generic?: Generic, product?: SharedProduct) {
    if (adding) return;
    adding = true;
    const was = text;
    text = '';
    found = [];
    const failed = await put({
      name: typed.name || was,
      generic: generic?.id,
      product: product?.id,
      quantity: typed.quantity,
    });
    error = failed;
    if (failed) text = was;
    await load();
    adding = false;
    input?.focus();
  }

  async function addAll(all: string[]) {
    if (adding) return;
    adding = true;
    const was = text;
    text = '';
    found = [];
    let failed = '';
    for (const entry of all) {
      const { name, quantity } = parseEntry(entry);
      failed = (await put({ name, quantity })) || failed;
    }
    error = failed;
    if (failed) text = was;
    await load();
    adding = false;
    input?.focus();
  }

  async function add(e: SubmitEvent) {
    e.preventDefault();
    if (many) await addAll(entries);
    else if (typed.name) await addThis();
  }

  /** A pasted list goes on at once, one item per line. */
  async function paste(e: ClipboardEvent) {
    const pasted = splitEntries(e.clipboardData?.getData('text') ?? '');
    if (pasted.length < 2) return;
    e.preventDefault();
    await addAll(pasted);
  }

  async function addScanned(what: { product?: SharedProduct; name?: string }): Promise<string> {
    const failed = await put({ product: what.product?.id, name: what.name });
    await load();
    return failed;
  }

  async function save(item: SharedItem, change: { quantity: string; note: string }) {
    try {
      await editShared(token, item.id, change, lang);
      await load();
      return '';
    } catch (err) {
      return errorMessage(err);
    }
  }

  async function remove(item: SharedItem) {
    try {
      await removeShared(token, item.id);
      await load();
      return '';
    } catch (err) {
      return errorMessage(err);
    }
  }

  onMount(() => {
    load();
    loadLook();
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
    <p class="text-center text-red-600 dark:text-red-400" role="alert">{error}</p>
  {/if}
  {#if list}
    <header class="flex items-center gap-2">
      <span
        class="grid size-9 shrink-0 place-items-center rounded-xl bg-brand-600 text-white"
        aria-hidden="true"
      >
        <Glyph icon={kindIcon(look?.kind ?? GROCERIES)} class="size-5" />
      </span>
      <span class="flex min-w-0 flex-1 flex-col">
        <span class="text-xs text-zinc-500 dark:text-zinc-400">{t('shared.by')}</span>
        <h1 class="truncate text-2xl leading-tight font-bold tracking-tight">{list.name}</h1>
      </span>
      <span class="shrink-0 text-sm text-zinc-500 dark:text-zinc-400">
        {tn('list.items', open.length)}
      </span>
    </header>

    {#if list.can_edit && !guest}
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
    {:else if canAdd}
      <div class="relative">
        <form class="flex gap-2" onsubmit={add}>
          <input
            bind:this={input}
            bind:value={text}
            onpaste={paste}
            placeholder={t('list.add')}
            aria-label={t('list.add')}
            maxlength="500"
            enterkeyhint="done"
            autocomplete="off"
          />
          {#if !text.trim() && groceries}
            <button
              type="button"
              class="btn-secondary shrink-0 px-3.5"
              onclick={() => (scanning = true)}
              aria-label={t('scan.open')}
            >
              <svg
                viewBox="0 0 24 24"
                class="size-5"
                fill="none"
                stroke="currentColor"
                stroke-width="2"
                stroke-linecap="round"
                aria-hidden="true"
              >
                <path
                  d="M4 8V5a1 1 0 0 1 1-1h3M16 4h3a1 1 0 0 1 1 1v3M20 16v3a1 1 0 0 1-1 1h-3M8 20H5a1 1 0 0 1-1-1v-3M8 8v8M11 8v8M14 8v8M17 8v8"
                />
              </svg>
            </button>
          {/if}
          <button
            class="btn-primary shrink-0 px-4"
            disabled={!text.trim() || adding}
            aria-label={t('list.add.button')}
          >
            <svg
              viewBox="0 0 24 24"
              class="size-5"
              fill="none"
              stroke="currentColor"
              stroke-width="2.5"
            >
              <path d="M12 5v14M5 12h14" stroke-linecap="round" />
            </svg>
          </button>
        </form>

        {#if many}
          <ul
            class="card absolute inset-x-0 top-full z-10 mt-2 p-0 shadow-lg"
            aria-label={t('list.suggestions')}
          >
            <li>
              <button
                class="flex w-full items-center gap-3 px-4 py-3 text-left"
                onclick={() => addAll(entries)}
              >
                <span class="w-7 text-center text-xl text-zinc-400" aria-hidden="true">+</span>
                <span class="min-w-0 flex-1">
                  <span class="font-medium">{tn('list.addmany', entries.length)}</span>
                  <span class="block truncate text-sm text-zinc-500">{entries.join(' · ')}</span>
                </span>
              </button>
            </li>
          </ul>
        {:else if typed.name}
          <ul
            class="card absolute inset-x-0 top-full z-10 mt-2 max-h-[70dvh] divide-y divide-zinc-100 overflow-y-auto p-0 shadow-lg dark:divide-zinc-800"
            aria-label={t('list.suggestions')}
          >
            {#each suggestions as g (g.id)}
              <li>
                <button
                  class="flex w-full items-center gap-3 px-4 py-3 text-left"
                  onclick={() => addThis(g)}
                >
                  <span class="grid w-7 place-items-center text-brand-700 dark:text-brand-400">
                    <Glyph icon={g.icon || g.emoji} class="size-6" />
                  </span>
                  <span class="flex-1">
                    <span class="font-medium">{nameOfGeneric(g)}</span>
                    {#if typed.quantity}<span class="text-sm text-zinc-500">
                        · {typed.quantity}
                      </span>{/if}
                  </span>
                  {#if onList.has(g.id)}
                    <span class="text-xs text-brand-700 dark:text-brand-400">
                      {t('list.onlist')}
                    </span>
                  {:else}
                    <span class="text-xs text-zinc-400">
                      {sectionLabel(
                        look?.sections.find((s) => s.key === g.section),
                        lang,
                      )}
                    </span>
                  {/if}
                </button>
              </li>
            {/each}
            {#if found.length}
              <li
                class="bg-zinc-50 px-4 pt-3 pb-1.5 text-xs font-semibold tracking-wide text-zinc-500 uppercase dark:bg-zinc-950/40 dark:text-zinc-400"
              >
                {t('list.products')}
              </li>
              {#each found as p (p.id)}
                <li>
                  <button
                    class="flex w-full items-center gap-3 px-4 py-2.5 text-left"
                    onclick={() => addThis(undefined, p)}
                  >
                    <Thumb product={asProduct(p)} />
                    <span class="flex min-w-0 flex-1 flex-col">
                      <span class="truncate font-medium">{productName(asProduct(p), lang)}</span>
                      <span class="truncate text-sm text-zinc-500 dark:text-zinc-400">
                        {productLine(asProduct(p))}
                      </span>
                    </span>
                    {#if onListProducts.has(p.id)}
                      <span class="shrink-0 text-xs text-brand-700 dark:text-brand-400">
                        {t('list.onlist')}
                      </span>
                    {/if}
                  </button>
                </li>
              {/each}
            {/if}
            {#if !typedIsGeneric}
              <li>
                <button
                  class="flex w-full items-center gap-3 px-4 py-3 text-left"
                  onclick={() => addThis()}
                >
                  <span class="w-7 text-center text-xl text-zinc-400" aria-hidden="true">+</span>
                  <span class="flex-1">{t('list.addtyped', { name: typed.name })}</span>
                </button>
              </li>
            {/if}
          </ul>
        {/if}
      </div>
      <button
        type="button"
        class="-mt-2 self-start text-sm text-zinc-500 underline dark:text-zinc-400"
        onclick={changeName}
      >
        {t('shared.who.change', { name: guest })}
      </button>
    {/if}

    {#each groups as group (group.section?.key ?? 'other')}
      <section>
        {#if look}{@render heading(group.section)}{/if}
        <ul class="card divide-y divide-zinc-100 p-0 dark:divide-zinc-800">
          {#each group.items as item (item.id)}
            {@render row(item)}
          {/each}
        </ul>
      </section>
    {/each}

    {#if !open.length}
      <section class="flex flex-col items-center gap-1 px-6 py-6 text-center">
        <img
          src={bought.length ? '/brand/carty-cheer.svg' : '/brand/carty.svg'}
          alt=""
          class="mb-2 size-32"
        />
        <h2 class="text-lg font-semibold">
          {bought.length ? t('list.done.title') : t('list.empty.title')}
        </h2>
      </section>
    {/if}

    {#if bought.length}
      <section class="mt-2">
        <h2 class="font-semibold">{t('shared.bought')}</h2>
        {#if list.can_tick}
          <p class="mb-3 text-sm text-zinc-500 dark:text-zinc-400">{t('list.recent.hint')}</p>
        {/if}
        <div class="flex flex-col gap-3">
          {#each boughtGroups as group (group.section?.key ?? 'other')}
            <div>
              {#if look}{@render heading(group.section)}{/if}
              <ul class="flex flex-wrap gap-2">
                {#each group.items as item (item.id)}
                  <li>
                    <button class="chip" disabled={!list.can_tick} onclick={() => tick(item)}>
                      <Glyph
                        icon={iconOf(item)}
                        class="size-4 text-brand-700 dark:text-brand-400"
                      />
                      {item.name}
                    </button>
                  </li>
                {/each}
              </ul>
            </div>
          {/each}
        </div>
      </section>
    {/if}

    {#if until}
      <p class="mt-2 text-center text-sm text-zinc-500 dark:text-zinc-400">{until}</p>
    {/if}
  {/if}
</main>

{#if scanning}
  <GuestScanSheet
    {lang}
    lookup={(code) => lookupShared(token, code)}
    add={addScanned}
    onclose={() => (scanning = false)}
  />
{/if}
{#if editing}
  {@const item = editing}
  <GuestItemSheet
    {item}
    onsave={(change) => save(item, change)}
    onremove={() => remove(item)}
    onclose={() => (editing = null)}
  />
{/if}

{#snippet heading(section: Section | undefined)}
  {@const label = sectionLabel(section, lang) || t('list.other')}
  <h2
    class="mb-1.5 flex items-center gap-1.5 px-1 text-xs font-semibold tracking-wide text-zinc-500 uppercase dark:text-zinc-400"
  >
    <Glyph icon={look?.sectionIcon(section) ?? 'package'} class="size-4 text-sm" />
    <span lang={section ? lang : 'en'}>{label}</span>
  </h2>
{/snippet}

{#snippet row(item: SharedItem)}
  {@const product = item.product ? asProduct(item.product) : undefined}
  {@const editable = !!item.mine && !!list?.can_edit}
  <li class="flex items-center gap-1 pr-3">
    {#if list?.can_tick}
      <button
        class="group grid size-14 shrink-0 place-items-center"
        onclick={() => tick(item)}
        aria-label={t('list.tick', { name: item.name })}
      >
        <span
          class="grid size-7 place-items-center rounded-full border-2 border-zinc-300 text-transparent transition group-hover:border-brand-500 group-active:bg-brand-500 group-active:text-white dark:border-zinc-600"
        >
          <svg
            viewBox="0 0 24 24"
            class="size-4"
            fill="none"
            stroke="currentColor"
            stroke-width="3"
          >
            <path d="M5 12.5l4.5 4.5L19 7.5" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
        </span>
      </button>
    {:else}
      <span class="w-4 shrink-0"></span>
    {/if}
    {#if product}
      <span class="mr-2 flex shrink-0">
        <Thumb {product} icon={iconOf(item)} zoom={item.name} />
      </span>
    {/if}
    <svelte:element
      this={editable ? 'button' : 'div'}
      class="flex min-w-0 flex-1 items-center gap-3 py-3 text-left"
      role={editable ? undefined : 'group'}
      onclick={editable ? () => (editing = item) : undefined}
      aria-label={editable ? t('list.edit', { name: item.name }) : undefined}
    >
      {#if !product}<Thumb icon={iconOf(item)} />{/if}
      <span class="flex min-w-0 flex-col">
        <span class="flex w-full items-baseline gap-2">
          <span class="truncate text-[1.05rem] font-medium">{item.name}</span>
          {#if item.quantity}
            <span
              class="shrink-0 rounded-full bg-brand-500/15 px-2 py-0.5 text-xs font-semibold text-brand-700 dark:text-brand-400"
            >
              {item.quantity}
            </span>
          {/if}
        </span>
        {#if product && productLine(product)}
          <span class="truncate text-sm text-zinc-500 dark:text-zinc-400">
            {productLine(product)}
          </span>
        {/if}
        {#if item.note}
          <span class="truncate text-sm text-zinc-500 dark:text-zinc-400">{item.note}</span>
        {/if}
      </span>
    </svelte:element>
    {#if item.guest}
      <span class="max-w-24 shrink-0 truncate text-xs text-zinc-400">{item.guest}</span>
    {/if}
  </li>
{/snippet}
