import { analysisTooltipLayout, analysisTooltipPosition } from './analysis-tooltip-layout';

describe('analysis tooltip layout', () => {
  it('keeps short lists in one column and splits long lists when space allows', () => {
    const viewport = { width: 1200, height: 800 };
    expect(analysisTooltipLayout(viewport, 300).columns).toBe(1);
    expect(analysisTooltipLayout(viewport, 1500).columns).toBe(3);
  });

  it('limits columns to the available width', () => {
    const layout = analysisTooltipLayout({ width: 550, height: 600 }, 4000);
    expect(layout.columns).toBe(2);
    expect(layout.width).toBeLessThanOrEqual(526);
  });

  it('uses a readable single column for pinned tooltips on small screens', () => {
    const layout = analysisTooltipLayout({ width: 390, height: 800 }, 1800, true);
    expect(layout.columns).toBe(1);
    expect(layout.width).toBe(366);
  });

  it('keeps the tooltip inside the viewport near the edges', () => {
    expect(analysisTooltipPosition(
      { width: 800, height: 600 },
      { x: 790, y: 590 },
      { width: 300, height: 500 },
    )).toEqual({ left: 474, top: 74 });
  });

  it('places the measured tooltip below when it fits and above when it does not', () => {
    const viewport = { width: 800, height: 600 };
    const size = { width: 260, height: 240 };
    expect(analysisTooltipPosition(viewport, { x: 100, y: 100 }, size).top).toBe(116);
    expect(analysisTooltipPosition(viewport, { x: 100, y: 450 }, size).top).toBe(194);
  });

  it('uses the roomier side and stays inside the viewport when neither side fits', () => {
    const viewport = { width: 800, height: 600 };
    const size = { width: 260, height: 480 };
    expect(analysisTooltipPosition(viewport, { x: 100, y: 200 }, size).top).toBe(108);
    expect(analysisTooltipPosition(viewport, { x: 100, y: 400 }, size).top).toBe(12);
  });
});
