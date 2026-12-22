import type { DeckCardGroup } from '../../models/deck-editor.models';
import { groupDeckTokenSources } from './deck-token-groups';

const COSMETICS_SECTION: DeckCardGroup = {
  id: 'cosmetics',
  title: 'deckBuilder.deckList.cosmetics.sectionTitle',
  cards: [],
  quantity: 0,
};

export function deckEditorDisplayGroups(
  cardGroups: readonly DeckCardGroup[],
  includeCosmeticsSection: boolean,
  cosmeticsPosition: 'start' | 'end' = 'start',
): DeckCardGroup[] {
  const groups = cardGroups.map((group) => {
    if (group.id !== 'tokens') {
      return group;
    }

    const tokenGroups = groupDeckTokenSources(group.tokens ?? []);
    const unresolvedTokenGroups = groupDeckTokenSources(group.unresolvedTokens ?? []);
    return { ...group, tokenGroups, unresolvedTokenGroups, quantity: tokenGroups.length };
  });

  if (!includeCosmeticsSection) {
    return groups;
  }

  return cosmeticsPosition === 'end' ? [...groups, COSMETICS_SECTION] : [COSMETICS_SECTION, ...groups];
}
