import { ManaCurveBucket } from '../../../services/deck-analysis.service';

export function manaCurvePlot(buckets: readonly ManaCurveBucket[]) {
  const peak = Math.max(1, ...buckets.map((bucket) => bucket.total));
  const roughStep = Math.max(1, peak / 4);
  const magnitude = 10 ** Math.floor(Math.log10(roughStep));
  const step = ([1, 2, 5, 10].find((value) => value * magnitude >= roughStep) ?? 10) * magnitude;
  const maximum = Math.max(step * 2, Math.ceil((peak * 1.15) / step) * step);
  const ticks = Array.from({ length: Math.round(maximum / step) + 1 }, (_, index) => ({
    value: index * step,
    percent: (index * step / maximum) * 100,
  }));

  return {
    maximum,
    ticks,
    buckets: buckets.map((bucket) => ({
      ...bucket,
      percent: (bucket.total / maximum) * 100,
      permanentShare: bucket.total ? (bucket.permanents / bucket.total) * 100 : 0,
    })),
  };
}
