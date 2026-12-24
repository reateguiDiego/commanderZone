import { OPENING_HAND_GAP, openingHandCardWidth, openingHandColumns } from './opening-hand-layout';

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
});
