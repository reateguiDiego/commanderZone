import type { Card } from '../../../core/models/card.model';
import type { DeckCard } from '../../../core/models/deck.model';
import type { ManaSourceColor } from './deck-mana-source-profiles';

const COLORS: readonly ManaSourceColor[] = ['W', 'U', 'B', 'R', 'G', 'C'];

export function manaSourceCardsByColor(
  entries: readonly DeckCard[],
  colorsFor: (entry: DeckCard) => readonly ManaSourceColor[],
  nameFor: (card: Card) => string,
) {
  const grouped = new Map<ManaSourceColor, Map<string, { name: string; quantity: number }>>(
    COLORS.map((color) => [color, new Map()]),
  );
  const counts: Record<ManaSourceColor, number> = { W: 0, U: 0, B: 0, R: 0, G: 0, C: 0 };

  for (const entry of entries) {
    const key = entry.card.oracleId || entry.card.name;
    for (const color of new Set(colorsFor(entry))) {
      counts[color] += entry.quantity;
      const cards = grouped.get(color)!;
      const current = cards.get(key);
      if (current) current.quantity += entry.quantity;
      else cards.set(key, { name: nameFor(entry.card), quantity: entry.quantity });
    }
  }

  const items = Object.fromEntries(COLORS.map((color) => [
    color,
    Array.from(grouped.get(color)!.values())
      .sort((a, b) => a.name.localeCompare(b.name))
      .map(({ name, quantity }) => quantity > 1 ? `${quantity}x ${name}` : name),
  ])) as Record<ManaSourceColor, string[]>;
  return { counts, items };
}
