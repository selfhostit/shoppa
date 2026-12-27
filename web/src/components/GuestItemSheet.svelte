<script lang="ts">
  import { t } from '../lib/i18n';
  import type { SharedItem } from '../lib/shares';
  import Sheet from './Sheet.svelte';

  // Something a guest added through their link: they change how many and the
  // note, or take it off again. What the household added they only tick off.
  let {
    item,
    onsave,
    onremove,
    onclose,
  }: {
    item: SharedItem;
    onsave: (change: { quantity: string; note: string }) => Promise<string>;
    onremove: () => Promise<string>;
    onclose: () => void;
  } = $props();

  // svelte-ignore state_referenced_locally
  let quantity = $state(item.quantity);
  // svelte-ignore state_referenced_locally
  let note = $state(item.note);
  let error = $state('');
  let busy = $state(false);

  async function save(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = await onsave({ quantity, note });
    busy = false;
    if (!error) onclose();
  }

  async function remove() {
    busy = true;
    error = await onremove();
    busy = false;
    if (!error) onclose();
  }
</script>

<Sheet title={item.name} {onclose}>
  <form class="flex flex-col gap-4" onsubmit={save}>
    <label class="flex flex-col gap-1.5">
      <span class="text-sm font-medium">{t('item.quantity')}</span>
      <input bind:value={quantity} maxlength="20" placeholder={t('item.quantity.placeholder')} />
    </label>
    <label class="flex flex-col gap-1.5">
      <span class="text-sm font-medium">{t('item.note')}</span>
      <input bind:value={note} maxlength="200" placeholder={t('item.note.placeholder')} />
    </label>
    {#if error}
      <p class="text-sm text-red-600 dark:text-red-400" role="alert">{error}</p>
    {/if}
    <button class="btn-primary" disabled={busy}>{t('item.save')}</button>
    <button
      type="button"
      class="btn-secondary text-red-600 dark:text-red-400"
      disabled={busy}
      onclick={remove}
    >
      {t('item.remove')}
    </button>
  </form>
</Sheet>
