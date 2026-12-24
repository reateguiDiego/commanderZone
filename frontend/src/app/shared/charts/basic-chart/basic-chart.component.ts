import {
  afterRenderEffect,
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  ElementRef,
  inject,
  input,
  output,
  viewChild,
} from '@angular/core';
import { AppThemeService } from '../../../core/theme/app-theme.service';
import { BasicChartDefinition, BasicChartHandle } from '../basic-chart.model';

@Component({
  selector: 'app-basic-chart',
  templateUrl: './basic-chart.component.html',
  styleUrl: './basic-chart.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BasicChartComponent {
  readonly definition = input.required<BasicChartDefinition>();
  readonly description = input('');
  readonly rendered = output<void>();
  private readonly theme = inject(AppThemeService);
  private readonly canvas = viewChild.required<ElementRef<HTMLCanvasElement>>('canvas');
  private chart: BasicChartHandle | null = null;
  private renderVersion = 0;

  constructor() {
    inject(DestroyRef).onDestroy(() => {
      this.renderVersion++;
      this.chart?.destroy();
    });

    afterRenderEffect(() => {
      const definition = this.definition();
      this.theme.themeId();
      const canvas = this.canvas().nativeElement;
      void this.render(canvas, definition, ++this.renderVersion);
    });
  }

  private async render(canvas: HTMLCanvasElement, definition: BasicChartDefinition, version: number): Promise<void> {
    const view = canvas.ownerDocument.defaultView;
    if (!view?.CanvasRenderingContext2D) return;

    let runtime: typeof import('../basic-chart-runtime');
    try {
      runtime = await import('../basic-chart-runtime');
    } catch {
      return;
    }
    if (version !== this.renderVersion) return;

    const styles = view.getComputedStyle(canvas);
    const resolveColor = (color: string): string => {
      const variable = /^var\((--[\w-]+)\)$/.exec(color)?.[1];
      return variable ? styles.getPropertyValue(variable).trim() || color : color;
    };

    if (this.chart) {
      this.chart.update(definition, resolveColor);
    } else {
      this.chart = runtime.createBasicChart(canvas, definition, resolveColor);
      this.rendered.emit();
    }
  }
}
