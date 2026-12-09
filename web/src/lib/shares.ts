import type { RecordModel } from 'pocketbase';
import { pb } from './pb';

// A link that shows one list to someone outside the household, with no
// account (backend/app/shares.go).

export interface Share extends RecordModel {
  list: string;
  token: string;
  can_tick: boolean;
  /** the guest can add, and take off what they added; they can tick off too */
  can_edit: boolean;
  /** when the link stops working; empty for links that never do */
  expires: string;
}

/** What a link lets its guest do. */
export type Access = 'view' | 'tick' | 'edit';

export function accessOf(share: Pick<Share, 'can_tick' | 'can_edit'>): Access {
  return share.can_edit ? 'edit' : share.can_tick ? 'tick' : 'view';
}

/** An item as a guest sees it. */
export type SharedItem = {
  id: string;
  name: string;
  quantity: string;
  note: string;
  checked: boolean;
  /** added through this link: the guest can take it off */
  mine?: boolean;
  /** the name the guest gave, on what they added */
  guest?: string;
};

/** A list as a guest sees it. */
export type SharedList = {
  name: string;
  kind: string;
  can_tick: boolean;
  can_edit: boolean;
  expires: string;
  items: SharedItem[];
};

const SHARED = '/shared/';

/** The address a share opens, to send to the guest. */
export function shareUrl(share: Share, origin = location.origin): string {
  return origin + SHARED + share.token;
}

/** The token in a guest's address, or '' when this isn't one. */
export function sharedToken(path = location.pathname): string {
  return path.startsWith(SHARED) ? path.slice(SHARED.length).split('/')[0] : '';
}

export function sharesOf(list: string): Promise<Share[]> {
  return pb.collection<Share>('shares').getFullList({
    filter: pb.filter('list = {:list}', { list }),
    sort: 'created',
    // a newer list's shares don't cancel the sheet's other requests
    requestKey: null,
  });
}

/** A new link to a list; it works for 15 days. */
export function share(list: string, access: Access): Promise<Share> {
  return pb
    .collection<Share>('shares')
    .create({ list, can_tick: access !== 'view', can_edit: access === 'edit' });
}

export function unshare(share: Share): Promise<boolean> {
  return pb.collection('shares').delete(share.id);
}

/** What a guest's link shows, with item names in their language. */
export function openShared(token: string, lang: string): Promise<SharedList> {
  return pb.send<SharedList>(`/api/app/shared/${encodeURIComponent(token)}`, {
    query: { lang },
  });
}

/** Ticks an item off for a guest, or puts it back. */
export function tickShared(token: string, item: string, checked: boolean): Promise<void> {
  return pb.send(`/api/app/shared/${encodeURIComponent(token)}/items/${item}`, {
    method: 'POST',
    body: { checked },
  });
}

/** What a guest puts on the list, as who. */
export type GuestEntry = { name: string; quantity: string; guest: string; lang: string };

/** Puts something on the list for a guest whose link lets them add. */
export function addShared(token: string, entry: GuestEntry): Promise<SharedItem> {
  return pb.send<SharedItem>(`/api/app/shared/${encodeURIComponent(token)}/items`, {
    method: 'POST',
    body: entry,
  });
}

/** Takes off something the guest added themselves. */
export function removeShared(token: string, item: string): Promise<void> {
  return pb.send(`/api/app/shared/${encodeURIComponent(token)}/items/${item}`, {
    method: 'DELETE',
  });
}

const GUEST_NAME = 'shoppa.guest';

/** The name a guest gave on this phone before, or ''. */
export function savedGuestName(): string {
  try {
    return localStorage.getItem(GUEST_NAME) ?? '';
  } catch {
    return '';
  }
}

export function saveGuestName(name: string) {
  try {
    localStorage.setItem(GUEST_NAME, name);
  } catch {
    // not kept: they type it again next time
  }
}
