import type { DeckCardGroup } from '../../models/deck-editor.models';

const COSMETICS_SECTION: DeckCardGroup = {
  id: 'cosmetics',
  title: 'deckBuilder.deckList.cosmetics.sectionTitle',
  cards: [],
  quantity: 0,
};

export function deckEditorDisplayGroups(
  cardGroups: readonly DeckCardGroup[],
  includeCosmeticsSection: boolean,
): DeckCardGroup[] {
  return includeCosmeticsSection
    ? [COSMETICS_SECTION, ...cardGroups]
    : [...cardGroups];
}
