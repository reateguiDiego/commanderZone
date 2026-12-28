import type { DeckAnalysisManaSourceProfile } from '../deck-analysis-store.token';
import { manaBalanceRange, manaSourceChart, manaSourceFallback, manaSourceSlices } from './mana-source-visuals';

const profiles: readonly DeckAnalysisManaSourceProfile[] = [
  { color: 'W', label: 'White', sourceCount: 6, sourcePercent: 75, demandCount: 1, demandPercent: 25 },
  { color: 'B', label: 'Black', sourceCount: 2, sourcePercent: 25, demandCount: 3, demandPercent: 75 },
  { color: 'C', label: 'Colorless', sourceCount: 0, sourcePercent: 0, demandCount: 0, demandPercent: 0 },
];

describe('mana source visuals', () => {
  it('maps each visible slice to its proportion and translated title key', () => {
    expect(manaSourceSlices(profiles).map(({ color, start, size, title }) => ({ color, start, size, title })))
      .toEqual([
        { color: 'W', start: 0, size: 75, title: 'common.ui.whiteMana' },
        { color: 'B', start: 75, size: 25, title: 'common.ui.blackMana' },
      ]);
    expect(manaSourceSlices([])).toEqual([]);
  });

  it('uses source counts for the doughnut and omits empty slices', () => {
    const chart = manaSourceChart(profiles);
    expect(chart.type).toBe('doughnut');
    expect(chart.labels).toEqual(['W', 'B']);
    expect(chart.series[0].values).toEqual([6, 2]);
    expect(manaSourceFallback(profiles)).toContain('75%');
  });

  it('keeps the comparison range independent of which share is larger', () => {
    expect(manaBalanceRange(profiles[0])).toEqual({ start: 25, width: 50 });
    expect(manaBalanceRange(profiles[1])).toEqual({ start: 25, width: 50 });
    expect(manaBalanceRange(profiles[2])).toEqual({ start: 0, width: 0 });
  });

  it('shows an empty fallback when there are no sources', () => {
    expect(manaSourceFallback([profiles[2]])).not.toContain('conic-gradient');
  });
});
