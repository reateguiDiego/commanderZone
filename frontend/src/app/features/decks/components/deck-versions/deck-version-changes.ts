import { DeckVersionChange, DeckVersionDelta } from '../../../../core/models/deck-version.model';

/** Find restore points that change the current composition, in one pass. */
export function getRestorableChangeIds(changes: readonly DeckVersionChange[]): ReadonlySet<string> {
  const quantities = new Map<string, { current: number; restored: number }>();
  const available = new Set<string>();
  let differences = 0;
  for (const change of changes) {
    for (const card of change.cards) {
      const key = `${card.i}:${card.s}`;
      const previous = quantities.get(key);
      if (previous && previous.current !== previous.restored) differences--;
      const current = previous?.current ?? card.a;
      quantities.set(key, { current, restored: card.b });
      if (current !== card.b) differences++;
    }
    if (differences > 0) available.add(change.id);
  }
  return available;
}

/** Summarize the net effect of undoing the selected change and all later changes. */
export function restoreChangePreview(changes: readonly DeckVersionChange[], targetId: string): DeckVersionDelta[] {
  const deltas = new Map<string, DeckVersionDelta>();
  for (const change of changes) {
    for (const card of change.cards) {
      const key = `${card.i}:${card.s}`;
      const existing = deltas.get(key);
      deltas.set(key, { i: card.i, s: card.s, b: existing?.b ?? card.a, a: card.b });
    }
    if (change.id === targetId) {
      return [...deltas.values()].filter((card) => card.b !== card.a);
    }
  }
  return [];
}
