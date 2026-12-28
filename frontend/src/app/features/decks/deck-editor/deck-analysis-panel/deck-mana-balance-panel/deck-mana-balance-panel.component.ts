import { RuntimeTranslatePipe } from '../../../../../core/localization/runtime-translate.pipe';
import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { BasicChartComponent } from '../../../../../shared/charts/basic-chart/basic-chart.component';
import { ManaSymbolsComponent } from '../../../../../shared/mana/mana-symbols/mana-symbols.component';
import { DECK_ANALYSIS_STORE } from '../deck-analysis-store.token';
import { manaBalanceRange, manaSourceChart, manaSourceFallback, manaSourceSlices } from './mana-source-visuals';
import { AnalysisTooltipTriggerDirective } from '../deck-analysis-tooltip/analysis-tooltip-trigger.directive';

@Component({
  selector: 'app-deck-mana-balance-panel',
  imports: [NgTemplateOutlet, RuntimeTranslatePipe, ManaSymbolsComponent, BasicChartComponent, AnalysisTooltipTriggerDirective],
  templateUrl: './deck-mana-balance-panel.component.html',
  styleUrl: './deck-mana-balance-panel.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckManaBalancePanelComponent {
  readonly store = inject(DECK_ANALYSIS_STORE);
  readonly symbolCount = computed(() => this.store.manaSourceProfiles()
    .reduce((total, profile) => total + profile.demandCount, 0));
  readonly chart = computed(() => manaSourceChart(this.store.manaSourceProfiles()));
  readonly slices = computed(() => manaSourceSlices(this.store.manaSourceProfiles()));
  readonly fallback = computed(() => manaSourceFallback(this.store.manaSourceProfiles()));
  readonly chartRendered = signal(false);
  readonly balanceRows = computed(() => this.store.manaSourceProfiles()
    .map((profile) => ({ ...profile, range: manaBalanceRange(profile) })));

}
