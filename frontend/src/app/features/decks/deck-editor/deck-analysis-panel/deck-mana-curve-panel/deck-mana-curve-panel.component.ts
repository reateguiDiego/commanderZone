import { RuntimeTranslatePipe } from '../../../../../core/localization/runtime-translate.pipe';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';
import { BasicChartDefinition } from '../../../../../shared/charts/basic-chart.model';
import { BasicChartComponent } from '../../../../../shared/charts/basic-chart/basic-chart.component';
import { DECK_ANALYSIS_STORE } from '../deck-analysis-store.token';
import { manaCurvePlot } from './mana-curve-plot';
import { AnalysisTooltipTriggerDirective } from '../deck-analysis-tooltip/analysis-tooltip-trigger.directive';

@Component({
  selector: 'app-deck-mana-curve-panel',
  imports: [RuntimeTranslatePipe, LucideAngularModule, BasicChartComponent, AnalysisTooltipTriggerDirective],
  templateUrl: './deck-mana-curve-panel.component.html',
  styleUrl: './deck-mana-curve-panel.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckManaCurvePanelComponent {
  readonly store = inject(DECK_ANALYSIS_STORE);
  readonly curveCollapsed = signal(false);
  readonly chartRendered = signal(false);
  readonly plot = computed(() => manaCurvePlot(this.store.analysis().manaCurve));
  readonly chart = computed<BasicChartDefinition>(() => {
    const buckets = this.store.analysis().manaCurve;
    return {
      type: 'bar',
      labels: buckets.map((bucket) => this.store.curveManaValueLabel(bucket.manaValue)),
      series: [
        { label: 'permanents', values: buckets.map((bucket) => bucket.permanents), color: 'var(--cz-primary)' },
        { label: 'spells', values: buckets.map((bucket) => bucket.spells), color: 'var(--cz-info)' },
      ],
      stacked: true,
      barAppearance: 'soft',
      showAxes: false,
      showLegend: false,
      showTooltip: false,
      maximum: this.plot().maximum,
    };
  });

  toggleCurve(): void {
    this.curveCollapsed.update((collapsed) => !collapsed);
  }
}
