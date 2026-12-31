import { DeckImportResponse } from '../../../core/models/api-responses.model';
import { DeckCard } from '../../../core/models/deck.model';
import { ImportStats } from '../models/deck-editor.models';

export function isPlayableDeckEntry(entry: DeckCard): boolean {
  return entry.section === 'commander' || entry.section === 'main';
}

export function deckImportStats({ deck, summary, missing }: DeckImportResponse): ImportStats {
  const cards = deck.cards ?? [];
  const playable = summary?.playableTotal ?? (summary
    ? summary.mainCount + summary.commanderCount
    : cards.filter(isPlayableDeckEntry).reduce((total, entry) => total + entry.quantity, 0));

  return {
    parsedCards: summary?.parsedCards ?? 0,
    importedCards: summary?.importedCards ?? cards.reduce((total, entry) => total + entry.quantity, 0),
    missingCards: summary?.missingCards ?? missing.length,
    invalidSize: deck.format === 'commander' && playable !== 100 ? playable : null,
  };
}
