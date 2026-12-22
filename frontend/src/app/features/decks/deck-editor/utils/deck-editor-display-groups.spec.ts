import type { DeckCardGroup } from '../../models/deck-editor.models';
import { deckEditorDisplayGroups } from './deck-editor-display-groups';

describe('deckEditorDisplayGroups', () => {
  const groups: DeckCardGroup[] = [
    { id: 'creature', title: 'Creatures', cards: [], quantity: 0 },
    { id: 'tokens', title: 'Tokens', cards: [], quantity: 0 },
  ];

  it('places cosmetics before the sections by default', () => {
    expect(deckEditorDisplayGroups(groups, true).map((group) => group.id))
      .toEqual(['cosmetics', 'creature', 'tokens']);
  });

  it('places cosmetics after every section when requested', () => {
    expect(deckEditorDisplayGroups(groups, true, 'end').map((group) => group.id))
      .toEqual(['creature', 'tokens', 'cosmetics']);
  });

  it('omits cosmetics when unavailable', () => {
    expect(deckEditorDisplayGroups(groups, false, 'end').map((group) => group.id))
      .toEqual(['creature', 'tokens']);
  });
});
