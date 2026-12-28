import { Card } from '../../../../core/models/card.model';
import { GameCardInstance } from '../../../../core/models/game.model';

/** Presentation-only card for previews of search results that are not on the table yet. */
export function cardPreviewInstance(card: Card): GameCardInstance {
  return {
    ...card,
    instanceId: `preview:${card.scryfallId}`,
    imageUris: { ...card.imageUris },
    tapped: false,
  };
}
