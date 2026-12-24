export const OPENING_HAND_GAP = 12;

const MIN_CARD_WIDTH = 112;
const MAX_COLUMNS = 7;

export function openingHandColumns(width: number): number {
  return Math.max(1, Math.min(MAX_COLUMNS, Math.floor(
    (width + OPENING_HAND_GAP - MIN_CARD_WIDTH * 0.25) / (MIN_CARD_WIDTH + OPENING_HAND_GAP),
  )));
}

export function openingHandCardWidth(width: number, columns: number): number {
  // Reserve half of the 25% enlargement at each outside edge.
  return Math.max(0, (width - (columns - 1) * OPENING_HAND_GAP) / (columns + 0.25));
}
