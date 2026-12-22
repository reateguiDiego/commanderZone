import type { DeckTokenSource } from '../../../../core/models/deck.model';
import type { DeckTokenGroup } from '../../models/deck-editor.models';

export function groupDeckTokenSources<T extends { scryfallId: string }>(
  entries: readonly { token: T; sourceCard: DeckTokenSource }[],
): DeckTokenGroup<T>[] {
  const groups = new Map<string, DeckTokenGroup<T>>();

  for (const { token, sourceCard } of entries) {
    const group = groups.get(token.scryfallId);
    if (!group) {
      groups.set(token.scryfallId, { id: token.scryfallId, token, sources: [sourceCard] });
    } else if (!group.sources.some((source) => source.scryfallId === sourceCard.scryfallId)) {
      group.sources.push(sourceCard);
    }
  }

  return [...groups.values()];
}
