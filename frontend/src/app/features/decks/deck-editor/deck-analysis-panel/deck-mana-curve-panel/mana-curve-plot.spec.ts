import { manaCurvePlot } from './mana-curve-plot';

describe('manaCurvePlot', () => {
  it('leaves room above the tallest bar and produces whole-number ticks', () => {
    const plot = manaCurvePlot([
      { manaValue: 1, total: 8, permanents: 5, spells: 3 },
      { manaValue: 2, total: 19, permanents: 12, spells: 7 },
    ]);

    expect(plot.maximum).toBe(25);
    expect(plot.ticks.map((tick) => tick.value)).toEqual([0, 5, 10, 15, 20, 25]);
    expect(plot.buckets[1]?.percent).toBe(76);
    expect(plot.buckets[1]?.permanentShare).toBeCloseTo(63.16, 2);
  });

  it('keeps an empty curve usable', () => {
    const plot = manaCurvePlot([{ manaValue: 0, total: 0, permanents: 0, spells: 0 }]);
    expect(plot.maximum).toBeGreaterThan(0);
    expect(plot.buckets[0]?.percent).toBe(0);
    expect(plot.buckets[0]?.permanentShare).toBe(0);
  });
});
