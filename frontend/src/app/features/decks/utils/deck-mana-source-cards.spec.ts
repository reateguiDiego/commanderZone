import type { Card } from '../../../core/models/card.model';
import type { DeckCard } from '../../../core/models/deck.model';
import { manaSourceCardsByColor } from './deck-mana-source-cards';

function source(name: string, quantity: number, oracleId: string): DeckCard {
  const card: Card = {
    id: oracleId, scryfallId: oracleId, oracleId, name,
    manaCost: null, typeLine: 'Land', oracleText: null, colors: [], colorIdentity: [],
    legalities: {}, imageUris: {}, layout: 'normal', commanderLegal: true,
    set: null, collectorNumber: null,
  };
  return { id: `${oracleId}-${quantity}`, quantity, section: 'main', card };
}

describe('manaSourceCardsByColor', () => {
  it('groups printings and quantities for each color a source provides', () => {
    const entries = [source('Dual land', 2, 'dual'), source('Dual land', 1, 'dual'), source('Plains', 4, 'plains')];
    const result = manaSourceCardsByColor(
      entries,
      (entry) => entry.card.oracleId === 'dual' ? ['W', 'U'] : ['W'],
      (card) => card.name,
    );

    expect(result.counts.W).toBe(7);
    expect(result.counts.U).toBe(3);
    expect(result.items.W).toEqual(['3x Dual land', '4x Plains']);
    expect(result.items.U).toEqual(['3x Dual land']);
    expect(result.items.B).toEqual([]);
  });

  it('shows a single copy without a quantity prefix', () => {
    const result = manaSourceCardsByColor([source('Forest', 1, 'forest')], () => ['G'], (card) => card.name);
    expect(result.items.G).toEqual(['Forest']);
  });
});
