<script lang="ts">
  import { t } from '../lib/i18n';
  import type { List } from '../lib/list';
  import {
    accessOf,
    share,
    shareUrl,
    sharesOf,
    unshare,
    type Access,
    type Share,
  } from '../lib/shares';
  import { run } from '../lib/stores/status.svelte';

  // Links that show this list to someone outside the household, with no
  // account: to look at, to tick things off too, or to add as well. Each
  // works for 15 days.
  let { list }: { list: List } = $props();

  let shares = $state<Share[]>([]);
  let copied = $state('');

  // loaded quietly: the list sheet works without them
  $effect(() => {
    const id = list.id;
    sharesOf(id)
      .then((found) => id === list.id && (shares = found))
      .catch(() => (shares = []));
  });

  const kinds: Record<Access, { label: string; button: string }> = {
    view: { label: t('share.view'), button: t('share.new.view') },
    tick: { label: t('share.tick'), button: t('share.new.tick') },
    edit: { label: t('share.edit'), button: t('share.new.edit') },
  };

  const dateFormat = new Intl.DateTimeFormat(undefined, { day: 'numeric', month: 'short' });

  /** "until 24 Dec", or '' for a link that never runs out. */
  function until(s: Share): string {
    const at = s.expires ? new Date(s.expires.replace(' ', 'T')) : null;
    return at && !isNaN(at.getTime()) ? t('share.until', { date: dateFormat.format(at) }) : '';
  }

  async function add(access: Access) {
    await run(async () => {
      const s = await share(list.id, access);
      shares = [...shares, s];
      await send(s);
    });
  }

  /** The phone's share sheet where there is one, the clipboard otherwise. */
  async function send(s: Share) {
    const url = shareUrl(s);
    try {
      if (navigator.share) {
        await navigator.share({ title: list.name, url });
        return;
      }
    } catch {
      // closed, or not allowed: copy it instead
    }
    await navigator.clipboard?.writeText(url);
    copied = s.id;
  }

  async function stop(s: Share) {
    await run(async () => {
      await unshare(s);
      shares = shares.filter((x) => x.id !== s.id);
    });
  }
</script>

<div class="flex flex-col gap-2">
  <div>
    <span class="text-sm font-medium">{t('share.title')}</span>
    <p class="text-sm text-zinc-500 dark:text-zinc-400">{t('share.hint')}</p>
  </div>
  {#each shares as s (s.id)}
    <div class="flex items-center gap-2 text-sm">
      <span class="flex min-w-0 flex-1 flex-col">
        {kinds[accessOf(s)].label}
        {#if until(s)}<span class="text-xs text-zinc-500 dark:text-zinc-400">{until(s)}</span>{/if}
      </span>
      <button class="btn-secondary px-3 py-1.5 text-sm" onclick={() => send(s)}>
        {copied === s.id ? t('share.copied') : t('share.send')}
      </button>
      <button
        class="btn-secondary px-3 py-1.5 text-sm text-red-600 dark:text-red-400"
        onclick={() => stop(s)}
      >
        {t('share.stop')}
      </button>
    </div>
  {/each}
  <div class="flex flex-wrap gap-2">
    {#each ['view', 'tick', 'edit'] as const as access (access)}
      <button class="btn-secondary flex-1 text-sm whitespace-nowrap" onclick={() => add(access)}>
        {kinds[access].button}
      </button>
    {/each}
  </div>
</div>
