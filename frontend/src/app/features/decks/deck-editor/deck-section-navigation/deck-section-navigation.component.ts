import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { LucideAngularModule } from 'lucide-angular';
import { RuntimeTranslatePipe } from '../../../../core/localization/runtime-translate.pipe';
import { CzButtonDirective } from '../../../../shared/ui/button/button.directive';

type AnalysisRouteState = {
  readonly deck?: object;
  readonly routeIdentifier?: string;
};

@Component({
  selector: 'app-deck-section-navigation',
  imports: [RouterLink, LucideAngularModule, RuntimeTranslatePipe, CzButtonDirective],
  templateUrl: './deck-section-navigation.component.html',
  styleUrl: './deck-section-navigation.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '[class.section-navigation--inline]': 'inlineAction()',
  },
})
export class DeckSectionNavigationComponent {
  readonly analysisLink = input<readonly string[] | null>(null);
  readonly analysisState = input<AnalysisRouteState | null>(null);
  readonly analysisAriaLabel = input('shared.text.advancedAnalysis');
  readonly inlineAction = input(false);
}
