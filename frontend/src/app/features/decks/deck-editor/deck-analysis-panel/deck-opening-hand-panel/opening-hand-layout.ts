import { CARD_EXPANDED_SCALE } from '../../../../../shared/ui/motion/card-visual-motion';

export const OPENING_HAND_GAP = 12;
export const OPENING_HAND_LANDSCAPE_RATIO = 680 / 488;

const MIN_CARD_WIDTH = 112;
const MAX_COLUMNS = 7;

export function openingHandExpansionSpaceRatio(landscape: boolean): number {
  return (CARD_EXPANDED_SCALE * (landscape ? OPENING_HAND_LANDSCAPE_RATIO : 1) - 1) / 2;
}

export function openingHandColumns(width: number, hasLandscape = false): number {
  const edgeSpace = 2 * openingHandExpansionSpaceRatio(hasLandscape);
  return Math.max(1, Math.min(MAX_COLUMNS, Math.floor(
    (width + OPENING_HAND_GAP - MIN_CARD_WIDTH * edgeSpace) / (MIN_CARD_WIDTH + OPENING_HAND_GAP),
  )));
}

export function openingHandCardWidth(width: number, columns: number, hasLandscape = false): number {
  const edgeSpace = 2 * openingHandExpansionSpaceRatio(hasLandscape);
  return Math.max(0, (width - (columns - 1) * OPENING_HAND_GAP) / (columns + edgeSpace));
}
