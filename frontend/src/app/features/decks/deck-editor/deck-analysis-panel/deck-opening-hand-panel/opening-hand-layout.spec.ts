import { CARD_EXPANDED_SCALE } from '../../../../../shared/ui/motion/card-visual-motion';
import {
  OPENING_HAND_GAP, OPENING_HAND_LANDSCAPE_RATIO, openingHandCardWidth, openingHandColumns, openingHandExpansionSpaceRatio,
} from './opening-hand-layout';

describe('opening hand layout', () => {
  it('fits the enlarged cards and gaps inside the available width', () => {
    for (const width of [240, 360, 640, 900, 1400]) {
      const columns = openingHandColumns(width);
      const cardWidth = openingHandCardWidth(width, columns);
      const occupiedWidth = cardWidth * (columns + 0.25) + OPENING_HAND_GAP * (columns - 1);
      expect(occupiedWidth).toBeCloseTo(width);
    }
  });

  it('limits the number of columns and adapts to narrow screens', () => {
    expect(openingHandColumns(1400)).toBe(7);
    expect(openingHandColumns(240)).toBe(1);
    expect(openingHandColumns(360)).toBe(2);
  });

  it('reserves the full swapped dimensions for landscape previews', () => {
    for (const width of [240, 360, 640, 900, 1400]) {
      const columns = openingHandColumns(width, true);
      const cardWidth = openingHandCardWidth(width, columns, true);
      const edgeSpace = cardWidth * openingHandExpansionSpaceRatio(true);
      expect(columns * cardWidth + (columns - 1) * OPENING_HAND_GAP + 2 * edgeSpace).toBeCloseTo(width);
      expect(cardWidth + 2 * edgeSpace).toBeCloseTo(cardWidth * OPENING_HAND_LANDSCAPE_RATIO * CARD_EXPANDED_SCALE);
    }
  });
});
