import { DeckCardColumn, DeckCardGroup } from '../models/deck-editor.models';

export function deckCardGroupColumnWeight(group: DeckCardGroup): number {
  const headerWeight = 2;
  if (group.id === 'cosmetics') {
    return headerWeight + 6;
  }

  if (group.id === 'commander') {
    return headerWeight + Math.max(8, group.cards.length * 8);
  }

  return headerWeight + group.cards.reduce((total, entry) => total + Math.max(1, entry.quantity), 0);
}

export function balanceDeckCardColumns(
  groups: readonly DeckCardGroup[],
  requestedColumnCount: number,
): DeckCardColumn[] {
  if (groups.length === 0) {
    return [];
  }

  const columnCount = Math.min(groups.length, Math.max(1, Math.floor(requestedColumnCount)));
  const balancedGroups = orderedBalancedColumnGroups(groups, columnCount);

  return balancedGroups.map((column) => ({
    id: column.map((group) => group.id).join('-'),
    groups: column,
  }));
}

function orderedBalancedColumnGroups(groups: readonly DeckCardGroup[], columnCount: number): DeckCardGroup[][] {
  if (columnCount <= 1 || groups.length <= 1) {
    return [[...groups]];
  }

  let bestColumns: DeckCardGroup[][] = [[...groups]];
  let bestScore = Number.POSITIVE_INFINITY;
  let bestMaxWeight = Number.POSITIVE_INFINITY;

  const visit = (startIndex: number, remainingColumns: number, currentColumns: DeckCardGroup[][]): void => {
    if (remainingColumns === 1) {
      const candidate = [...currentColumns, groups.slice(startIndex)];
      const weights = candidate.map(cardColumnWeight);
      const maxWeight = Math.max(...weights);
      const score = maxWeight - Math.min(...weights);

      if (score < bestScore || (score === bestScore && maxWeight < bestMaxWeight)) {
        bestColumns = candidate;
        bestScore = score;
        bestMaxWeight = maxWeight;
      }
      return;
    }

    const maxEndIndex = groups.length - remainingColumns + 1;
    for (let endIndex = startIndex + 1; endIndex <= maxEndIndex; endIndex += 1) {
      visit(endIndex, remainingColumns - 1, [...currentColumns, groups.slice(startIndex, endIndex)]);
    }
  };

  visit(0, columnCount, []);

  return bestColumns;
}

function cardColumnWeight(groups: readonly DeckCardGroup[]): number {
  return groups.reduce((total, group) => total + deckCardGroupColumnWeight(group), 0);
}
