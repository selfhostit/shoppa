import { describe, expect, it } from 'vitest';
import type { Generic, Section } from './catalogue';
import { GuestLook } from './guest';
import type { SharedCatalogue, SharedItem } from './shares';

const section = (key: string, icon: string, kind?: 'groceries'): Section => ({
  key,
  kind,
  icon,
  en: key,
  nl: key,
  fr: key,
  el: key,
});

const generic = (id: string, name: string, sectionKey: string, icon: string, off = ''): Generic =>
  ({
    id,
    slug: id,
    kind: 'groceries',
    section: sectionKey,
    icon,
    emoji: '',
    name_en: name,
    name_nl: name,
    name_fr: name,
    name_el: name,
    aliases: '',
    off_categories: off,
    custom: false,
  }) as Generic;

const item = (over: Partial<SharedItem>): SharedItem => ({
  id: 'i',
  name: '',
  quantity: '',
  note: '',
  checked: false,
  generic: '',
  ...over,
});

describe('GuestLook', () => {
  const catalogue: SharedCatalogue = {
    kind: 'groceries',
    generics: [
      generic('milk', 'Milk', 'dairy', 'milk', 'en:milks'),
      generic('bread', 'Bread', 'bakery', 'bread'),
    ],
    choices: [
      {
        key: 'generic:bread',
        section: 'dairy',
        icon: '',
        emoji: '',
      } as SharedCatalogue['choices'][0],
    ],
    section_icons: [
      { key: 'groceries:bakery', icon: 'croissant' } as SharedCatalogue['section_icons'][0],
    ],
  };
  const look = new GuestLook(
    catalogue,
    [
      section('dairy', 'cheese', 'groceries'),
      section('bakery', 'wheat', 'groceries'),
      section('other', 'package'),
    ],
    'en',
  );

  it('places items as the household does', () => {
    // a catalogue item, in its own section with its own icon
    expect(look.sectionOf(item({ generic: 'milk' }))).toBe('dairy');
    expect(look.iconOf(item({ generic: 'milk' }))).toBe('milk');
    // the household moved bread to dairy
    expect(look.sectionOf(item({ generic: 'bread' }))).toBe('dairy');
    // a product is the catalogue item its categories name
    const product = {
      id: 'p',
      name: 'Halfvolle melk',
      name_nl: '',
      name_fr: '',
      brand: 'Boni',
      quantity: '1 L',
      categories: 'en:dairies,en:milks',
      image_url: '',
    };
    expect(look.sectionOf(item({ product }))).toBe('dairy');
    // a typed name that sounds like a catalogue item is one
    expect(look.sectionOf(item({ name: 'bread rolls' }))).toBe('bakery');
    // and anything else is Other
    expect(look.sectionOf(item({ name: 'birthday candles' }))).toBe('other');
    expect(look.iconOf(item({ name: 'birthday candles' }))).toBe('package');
  });

  it('shows the section icons the household picked', () => {
    expect(look.sectionIcon(look.sections.find((s) => s.key === 'bakery'))).toBe('croissant');
    expect(look.sectionIcon(look.sections.find((s) => s.key === 'dairy'))).toBe('cheese');
  });
});
