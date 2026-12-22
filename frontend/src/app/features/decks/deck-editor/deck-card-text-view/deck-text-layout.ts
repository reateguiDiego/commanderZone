import { DeckCardGroup } from '../../models/deck-editor.models';
import { balanceDeckCardColumns, deckCardGroupColumnWeight } from '../../utils/deck-card-column-layout';

export const DECK_TEXT_SPLIT_MIN_WIDTH = 800;
const SPLIT_MIN_ROWS = 24;
const UNSPLIT_GROUPS = new Set(['commander', 'cosmetics', 'tokens']);

export interface DeckTextGroup {
  readonly id: string;
  readonly group: DeckCardGroup;
  readonly continuation: boolean;
}

export interface DeckTextColumn {
  readonly id: string;
  readonly groups: DeckTextGroup[];
}

interface WeightedGroup extends DeckTextGroup {
  readonly weight: number;
}

export function buildDeckTextColumns(
  groups: readonly DeckCardGroup[],
  columnCount: number,
  canSplit: boolean,
): DeckTextColumn[] {
  if (!canSplit || columnCount < 2 || !groups.some(canSplitGroup)) {
    return balanceDeckCardColumns(groups, columnCount).map((column) => ({
      id: column.id,
      groups: column.groups.map((group) => ({ id: group.id, group, continuation: false })),
    }));
  }

  const parts: WeightedGroup[] = groups.flatMap((group): WeightedGroup[] => {
    if (!canSplitGroup(group)) {
      const weight = UNSPLIT_GROUPS.has(group.id) ? deckCardGroupColumnWeight(group) : group.cards.length + 2;
      return [{ id: group.id, group, continuation: false, weight }];
    }

    const midpoint = Math.ceil(group.cards.length / 2);
    return [
      {
        id: `${group.id}-start`,
        group: { ...group, cards: group.cards.slice(0, midpoint) },
        continuation: false,
        weight: midpoint + 2,
      },
      {
        id: `${group.id}-continued`,
        group: { ...group, cards: group.cards.slice(midpoint) },
        continuation: true,
        weight: group.cards.length - midpoint,
      },
    ];
  });

  const columns = balanceParts(parts, Math.min(columnCount, parts.length));
  return columns.map((column) => {
    const merged: DeckTextGroup[] = [];
    for (const part of column) {
      const previous = merged.at(-1);
      if (previous && part.continuation && previous.group.id === part.group.id) {
        merged[merged.length - 1] = {
          ...previous,
          group: { ...previous.group, cards: [...previous.group.cards, ...part.group.cards] },
        };
      } else {
        merged.push({ id: part.id, group: part.group, continuation: part.continuation });
      }
    }
    return { id: merged.map((part) => part.id).join('-'), groups: merged };
  });
}

function canSplitGroup(group: DeckCardGroup): boolean {
  return !UNSPLIT_GROUPS.has(group.id) && group.cards.length >= SPLIT_MIN_ROWS;
}

function balanceParts(parts: WeightedGroup[], count: number): WeightedGroup[][] {
  let best: WeightedGroup[][] = [parts];
  let bestScore = Number.POSITIVE_INFINITY;
  let bestMax = Number.POSITIVE_INFINITY;

  const visit = (start: number, remaining: number, columns: WeightedGroup[][]): void => {
    if (remaining === 1) {
      const candidate = [...columns, parts.slice(start)];
      const weights = candidate.map((column) => column.reduce((total, part) => total + part.weight, 0));
      const max = Math.max(...weights);
      const score = max - Math.min(...weights);
      if (score < bestScore || (score === bestScore && max < bestMax)) {
        best = candidate;
        bestScore = score;
        bestMax = max;
      }
      return;
    }

    for (let end = start + 1; end <= parts.length - remaining + 1; end += 1) {
      visit(end, remaining - 1, [...columns, parts.slice(start, end)]);
    }
  };

  visit(0, count, []);
  return best;
}
