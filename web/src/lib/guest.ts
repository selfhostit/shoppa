import {
  choiceKey,
  genericsFor,
  guess,
  OTHER,
  sectionIconKey,
  sectionsFor,
  type Generic,
  type Lang,
  type Section,
} from './catalogue';
import { kindOf } from './products';
import { asProduct, type SharedCatalogue, type SharedItem } from './shares';

// How a guest's phone shows a shared list as the household sees it: each
// item's icon and section, from the catalogue of the list's kind and the
// household's own picks. The same rules as the household's stores
// (stores/catalogue.svelte.ts and stores/choices.svelte.ts), without an
// account.
export class GuestLook {
  readonly sections: Section[];
  readonly generics: Generic[];
  private guesses = new Map<string, Generic | undefined>();

  constructor(
    readonly catalogue: SharedCatalogue,
    allSections: Section[],
    readonly lang: Lang,
  ) {
    this.sections = sectionsFor(allSections, catalogue.kind);
    this.generics = genericsFor(catalogue.generics, catalogue.kind);
  }

  get kind() {
    return this.catalogue.kind;
  }

  /** The catalogue item an item is, its product is a kind of, or its name sounds like. */
  catalogueItem(item: SharedItem): Generic | undefined {
    const known = item.product
      ? kindOf(asProduct(item.product), this.generics)
      : this.generics.find((g) => g.id === item.generic);
    if (known) return known;
    if (!this.guesses.has(item.name))
      this.guesses.set(item.name, guess(this.generics, item.name, this.lang));
    return this.guesses.get(item.name);
  }

  private choiceOf(item: SharedItem) {
    const key = choiceKey(
      { product: item.product?.id ?? '', generic: item.generic, name: item.name },
      this.kind,
    );
    return this.catalogue.choices.find((c) => c.key === key);
  }

  /** The section an item is in: the household's pick, or its own. */
  sectionOf(item: SharedItem): string {
    const fits = (key: string | undefined) =>
      key && this.sections.some((s) => s.key === key) ? key : '';
    return fits(this.choiceOf(item)?.section) || fits(this.catalogueItem(item)?.section) || OTHER;
  }

  /** An item's icon: the household's pick, its catalogue item's, or its section's. */
  iconOf(item: SharedItem): string {
    const choice = this.choiceOf(item);
    const it = this.catalogueItem(item);
    return (
      choice?.icon ||
      choice?.emoji ||
      it?.icon ||
      it?.emoji ||
      this.sectionIcon(this.sections.find((s) => s.key === this.sectionOf(item)))
    );
  }

  /** A section's icon: the household's pick, or its own. */
  sectionIcon(section: Section | undefined): string {
    const key = sectionIconKey(this.kind, section?.key ?? OTHER);
    return (
      this.catalogue.section_icons.find((s) => s.key === key)?.icon ||
      section?.icon ||
      section?.emoji ||
      'package'
    );
  }
}
