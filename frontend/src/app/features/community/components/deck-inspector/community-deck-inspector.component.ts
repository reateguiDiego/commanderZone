import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { RuntimeTranslatePipe } from '../../../../core/localization/runtime-translate.pipe';
import { CommunityDeckDetail } from '../../../../core/models/community.model';
import { TabListComponent, TabListItem } from '../../../../shared/ui/tab-list/tab-list.component';
import { DeckAnalysisPanelComponent } from '../../../decks/deck-editor/deck-analysis-panel/deck-analysis-panel.component';
import { DeckAnalysisTooltipComponent } from '../../../decks/deck-editor/deck-analysis-panel/deck-analysis-tooltip/deck-analysis-tooltip.component';
import { DeckSectionNavigationComponent } from '../../../decks/deck-editor/deck-section-navigation/deck-section-navigation.component';
import { ClientCommanderIssue, ClientCommanderValidationService } from '../../../decks/services/client-commander-validation.service';
import { CommunityDeckViewerStore } from '../deck-viewer/community-deck-viewer.store';

@Component({
  selector: 'app-community-deck-inspector',
  imports: [RuntimeTranslatePipe, TabListComponent, DeckSectionNavigationComponent, DeckAnalysisPanelComponent, DeckAnalysisTooltipComponent],
  templateUrl: './community-deck-inspector.component.html',
  styleUrl: './community-deck-inspector.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CommunityDeckInspectorComponent {
  private readonly validationService = inject(ClientCommanderValidationService);
  readonly store = inject(CommunityDeckViewerStore);

  readonly deck = input.required<CommunityDeckDetail>();
  readonly clientIssues = computed(() => this.validationService.validate(this.deck()));
  readonly commanderNames = computed(() => this.deck().commanders.map((commander) => commander.name).join(' / '));
  readonly advancedAnalysisLink = computed<readonly string[] | null>(() => this.deck().sourceUrl ? null : [
    '/community/decks',
    this.deck().publicSlug ?? this.deck().id,
    'analysis',
  ]);
  readonly tabItems: readonly TabListItem[] = [
    { id: 'analysis', label: 'deckBuilder.deckEditor.analysis', icon: 'bar-chart-3' },
  ];

  issueSeverityKey(issue: ClientCommanderIssue): string {
    return issue.severity === 'error'
      ? 'community.detail.readonly.validation.error'
      : 'shared.text.warning';
  }
}
