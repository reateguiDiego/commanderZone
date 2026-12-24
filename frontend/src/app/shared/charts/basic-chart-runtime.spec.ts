import { buildBasicChartConfiguration } from './basic-chart-runtime';

describe('basic chart configuration', () => {
  it('builds stacked bars with resolved theme colors', () => {
    const config = buildBasicChartConfiguration({
      type: 'bar',
      labels: ['0', '1'],
      series: [
        { label: 'Permanents', values: [1, 2], color: 'var(--cz-primary)' },
        { label: 'Spells', values: [0, 3], color: 'var(--cz-info)' },
      ],
      stacked: true,
      showAxes: false,
      maximum: 5,
    }, (color) => color === 'var(--cz-primary)' ? '#d2ac47' : '#38bdf8');

    expect(config.type).toBe('bar');
    expect(config.data.datasets[0]?.backgroundColor).toBe('#d2ac47');
    expect(config.data.datasets[1]?.data).toEqual([0, 3]);
    expect(config.options?.scales?.['y']).toMatchObject({ stacked: true, display: false, max: 5 });
  });

  it('resolves individual colors for doughnut slices', () => {
    const config = buildBasicChartConfiguration({
      type: 'doughnut',
      labels: ['A', 'B'],
      series: [{ label: 'Sources', values: [2, 3], color: ['first', 'second'] }],
      doughnutCutout: '72%',
    }, (color) => color.toUpperCase());

    expect(config.type).toBe('doughnut');
    expect(config.data.datasets[0]?.backgroundColor).toEqual(['FIRST', 'SECOND']);
    expect(config.options).toMatchObject({ cutout: '72%' });
  });
});
