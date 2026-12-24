import {
  ArcElement,
  BarController,
  BarElement,
  CategoryScale,
  Chart,
  ChartConfiguration,
  DoughnutController,
  Legend,
  LinearScale,
  PieController,
  Tooltip,
} from 'chart.js';
import { BasicChartDefinition, BasicChartHandle, BasicChartType } from './basic-chart.model';

Chart.register(
  BarController, BarElement, CategoryScale, LinearScale,
  DoughnutController, PieController, ArcElement, Legend, Tooltip,
);

type ChartInstance = Chart<BasicChartType, number[], string>;
type ColorResolver = (color: string) => string;

function shadeHex(color: string, amount: number): string {
  const hex = /^#([\da-f]{6})$/i.exec(color)?.[1];
  if (!hex) return color;

  const target = amount > 0 ? 255 : 0;
  const channels = [0, 2, 4].map((offset) => {
    const channel = Number.parseInt(hex.slice(offset, offset + 2), 16);
    return Math.round(channel + (target - channel) * Math.abs(amount));
  });
  return `rgb(${channels.join(', ')})`;
}

function softBarColor(color: string): (context: { chart: Chart }) => string | CanvasGradient {
  return ({ chart }) => {
    const area = chart.chartArea;
    if (!area || area.height <= 0) return color;

    const gradient = chart.ctx.createLinearGradient(0, area.bottom, 0, area.top);
    gradient.addColorStop(0, shadeHex(color, -0.22));
    gradient.addColorStop(0.7, color);
    gradient.addColorStop(1, shadeHex(color, 0.18));
    return gradient;
  };
}

export function buildBasicChartConfiguration(
  definition: BasicChartDefinition,
  resolveColor: ColorResolver,
): ChartConfiguration<BasicChartType, number[], string> {
  const isBar = definition.type === 'bar';
  return {
    type: definition.type,
    data: {
      labels: [...definition.labels],
      datasets: definition.series.map((series) => {
        const color = typeof series.color === 'string' ? resolveColor(series.color) : series.color.map(resolveColor);
        const soft = isBar && definition.barAppearance === 'soft';
        return {
          label: series.label,
          data: [...series.values],
          backgroundColor: soft && typeof color === 'string' ? softBarColor(color) : color,
          borderWidth: 0,
          ...(definition.type === 'doughnut' && definition.doughnutCutout ? {
            spacing: 2,
            borderRadius: 3,
          } : {}),
          ...(isBar ? {
            categoryPercentage: soft ? 0.58 : 0.74,
            barPercentage: 1,
            borderRadius: soft ? 6 : 3,
          } : {}),
        };
      }),
    },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      animation: false,
      layout: { padding: 0 },
      ...(definition.type === 'doughnut' && definition.doughnutCutout
        ? { cutout: definition.doughnutCutout } : {}),
      plugins: {
        legend: { display: definition.showLegend ?? !isBar },
        tooltip: { enabled: definition.showTooltip ?? true },
      },
      ...(isBar ? {
        scales: {
          x: { display: definition.showAxes ?? true, stacked: definition.stacked ?? false, offset: true },
          y: {
            display: definition.showAxes ?? true,
            stacked: definition.stacked ?? false,
            beginAtZero: true,
            ...(definition.maximum !== undefined ? { max: definition.maximum } : {}),
          },
        },
      } : {}),
    },
  };
}

export function createBasicChart(
  canvas: HTMLCanvasElement,
  definition: BasicChartDefinition,
  resolveColor: ColorResolver,
): BasicChartHandle {
  let chart: ChartInstance = new Chart(canvas, buildBasicChartConfiguration(definition, resolveColor));
  let type = definition.type;

  return {
    update(next, resolve) {
      const config = buildBasicChartConfiguration(next, resolve);
      if (type !== next.type) {
        chart.destroy();
        chart = new Chart(canvas, config);
        type = next.type;
        return;
      }
      chart.data = config.data;
      chart.options = config.options ?? {};
      chart.update('none');
    },
    destroy() {
      chart.destroy();
    },
  };
}
