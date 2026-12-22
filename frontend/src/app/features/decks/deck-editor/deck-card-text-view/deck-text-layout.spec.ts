import { Card } from '../../../../core/models/card.model';
import { DeckCard } from '../../../../core/models/deck.model';
import { DeckCardGroup } from '../../models/deck-editor.models';
import { buildDeckTextColumns } from './deck-text-layout';

describe('buildDeckTextColumns', () => {
  it('continues a long section in the next column without a second header', () => {
    const groups = [group('creature', 3), group('land', 30), group('instant', 4)];
    const columns = buildDeckTextColumns(groups, 2, true);
    const fragments = columns.flatMap((column) => column.groups).filter((part) => part.group.id === 'land');

    expect(columns).toHaveLength(2);
    expect(fragments.map((part) => part.continuation)).toEqual([false, true]);
    expect(fragments.flatMap((part) => part.group.cards)).toEqual(groups[1].cards);
    expect(columns[1].groups[0].continuation).toBe(true);
  });

  it('keeps sections intact when there is insufficient width', () => {
    const columns = buildDeckTextColumns([group('land', 30), group('instant', 3)], 2, false);

    expect(columns.flatMap((column) => column.groups).every((part) => !part.continuation)).toBe(true);
  });

  it('uses visible rows and keeps special sections intact', () => {
    const columns = buildDeckTextColumns([group('commander', 30), group('land', 1, 40)], 2, true);

    expect(columns.flatMap((column) => column.groups).every((part) => !part.continuation)).toBe(true);
  });
});

function group(id: string, rows: number, quantity = 1): DeckCardGroup {
  const cards: DeckCard[] = Array.from({ length: rows }, (_, index) => ({
    id: `${id}-${index}`,
    quantity,
    section: 'main',
    card: {} as Card,
  }));

  return { id, title: id, cards, quantity: rows * quantity };
}
