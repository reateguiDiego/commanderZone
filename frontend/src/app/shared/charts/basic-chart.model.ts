export type BasicChartType = 'bar' | 'pie' | 'doughnut';

export interface BasicChartSeries {
  readonly label: string;
  readonly values: readonly number[];
  /** A CSS color, a theme variable such as var(--cz-primary), or one color per slice. */
  readonly color: string | readonly string[];
}

export interface BasicChartDefinition {
  readonly type: BasicChartType;
  readonly labels: readonly string[];
  readonly series: readonly BasicChartSeries[];
  readonly stacked?: boolean;
  readonly showAxes?: boolean;
  readonly showLegend?: boolean;
  readonly showTooltip?: boolean;
  readonly maximum?: number;
  readonly barAppearance?: 'soft';
  readonly doughnutCutout?: string;
}

export interface BasicChartHandle {
  update(definition: BasicChartDefinition, resolveColor: (color: string) => string): void;
  destroy(): void;
}
