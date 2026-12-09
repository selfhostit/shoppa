import type { RecordModel } from 'pocketbase';
import type { Choice, Generic, SectionIcon } from './catalogue';
import type { Kind } from './kinds';
import { pb } from './pb';
import type { Product } from './products';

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
  /** the catalogue item it is, if any */
  generic: string;
  /** the exact product it is, if any */
  product?: SharedProduct;
};

/** An exact product as a guest sees it: Open Food Facts' data. */
export type SharedProduct = Pick<
  Product,
  'id' | 'name' | 'name_nl' | 'name_fr' | 'brand' | 'quantity' | 'categories' | 'image_url'
>;

/** A shared product where the app's product pictures and names take one. */
export const asProduct = (p: SharedProduct) => p as Product;

/** What a guest's phone needs to show the list as the household sees it. */
export type SharedCatalogue = {
  kind: Kind;
  generics: Generic[];
  choices: Choice[];
  section_icons: SectionIcon[];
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

/** What a guest puts on the list, as who: what they typed, or a catalogue item or product they picked. */
export type GuestEntry = {
  name?: string;
  generic?: string;
  product?: string;
  quantity: string;
  guest: string;
  lang: string;
};

const base = (token: string) => `/api/app/shared/${encodeURIComponent(token)}`;

/** Puts something on the list for a guest whose link lets them add. */
export function addShared(token: string, entry: GuestEntry): Promise<SharedItem> {
  return pb.send<SharedItem>(`${base(token)}/items`, { method: 'POST', body: entry });
}

/** Changes the quantity or note of something the guest added. */
export function editShared(
  token: string,
  item: string,
  change: { quantity?: string; note?: string },
  lang: string,
): Promise<SharedItem> {
  return pb.send<SharedItem>(`${base(token)}/items/${item}`, {
    method: 'PATCH',
    body: change,
    query: { lang },
  });
}

/** The catalogue of the shared list's kind, its sections' and items' icons. */
export function sharedCatalogue(token: string): Promise<SharedCatalogue> {
  return pb.send<SharedCatalogue>(`${base(token)}/catalogue`, {});
}

/** Products for what a guest is typing, best first; none when the search fails. */
export async function searchShared(
  token: string,
  q: string,
  lang: string,
): Promise<SharedProduct[]> {
  try {
    return await pb.send<SharedProduct[]>(`${base(token)}/search`, {
      query: { q, lang },
      requestKey: 'shared-search',
    });
  } catch {
    // a newer search took its place, or the server can't be reached
    return [];
  }
}

/** The product with this barcode, or null when nobody knows it. */
export async function lookupShared(token: string, code: string): Promise<SharedProduct | null> {
  try {
    return await pb.send<SharedProduct>(`${base(token)}/barcode/${encodeURIComponent(code)}`, {});
  } catch (err) {
    if ((err as { status?: number }).status === 404) return null;
    throw err;
  }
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
