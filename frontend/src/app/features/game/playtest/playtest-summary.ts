import type { PlaytestSession } from './playtest-persistence.service';

const COLOR_ORDER = ['W', 'U', 'B', 'R', 'G'] as const;

export interface PlaytestSummary {
  readonly sessionId: string;
  readonly userId: string;
  readonly deckName: string;
  readonly commanderNames: string;
  readonly colors: readonly string[];
  readonly artwork: string | null;
}

export function summarizePlaytest(session: PlaytestSession | null): PlaytestSummary | null {
  if (!session || session.snapshot.gamePhase === 'FINISHED') return null;
  const deckCommanders = session.deck.cards?.filter(entry => entry.section === 'commander').map(entry => entry.card) ?? [];
  const commanders = deckCommanders.length ? deckCommanders : session.deck.commanders ?? [];
  const colors = new Set(commanders.flatMap(card => card.colorIdentity ?? []));
  const orderedColors = COLOR_ORDER.filter(color => colors.has(color));
  const first = commanders[0];
  return {
    sessionId: session.sessionId,
    userId: session.userId,
    deckName: session.deck.name,
    commanderNames: commanders.map(card => card.printedName || card.name).join(' / '),
    colors: orderedColors.length ? orderedColors : commanders.length ? ['C'] : [],
    artwork: first?.imageUris?.art_crop ?? first?.cardFaces?.[0]?.imageUris?.art_crop ?? null,
  };
}
