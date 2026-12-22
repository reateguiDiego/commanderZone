import type { DeckTokenSource } from '../../../../core/models/deck.model';
import { groupDeckTokenSources } from './deck-token-groups';

describe('groupDeckTokenSources', () => {
  it('groups a token once and retains each distinct source', () => {
    const treasure = { scryfallId: 'treasure' };
    const clue = { scryfallId: 'clue' };
    const first = source('first');
    const second = source('second');

    const groups = groupDeckTokenSources([
      { token: treasure, sourceCard: first },
      { token: treasure, sourceCard: second },
      { token: treasure, sourceCard: first },
      { token: clue, sourceCard: first },
    ]);

    expect(groups.map((group) => group.id)).toEqual(['treasure', 'clue']);
    expect(groups[0].sources).toEqual([first, second]);
    expect(groups[1].sources).toEqual([first]);
  });
});

function source(id: string): DeckTokenSource {
  return { scryfallId: id, name: id, section: 'main' };
}
