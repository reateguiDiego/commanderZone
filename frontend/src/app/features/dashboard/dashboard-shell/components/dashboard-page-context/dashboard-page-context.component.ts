import { RuntimeTranslatePipe } from '../../../../../core/localization/runtime-translate.pipe';
import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';
import { PageHeaderAction, PageHeaderState } from '../../../../../core/ui/page-header.store';
import { BackButtonComponent } from '../../../../../shared/ui/back-button/back-button.component';
import { BracketPillComponent } from '../../../../../shared/ui/bracket-pill/bracket-pill.component';
import { CzButtonDirective } from '../../../../../shared/ui/button/button.directive';
import { HeroRuleComponent } from '../../../../../shared/ui/hero-rule/hero-rule.component';
import { PlayerInfoComponent } from '../../../../../shared/ui/player-info/player-info.component';
import { TextFitDirective } from '../../../../../shared/ui/text-fit/text-fit.directive';
import { TooltipComponent } from '../../../../../shared/ui/tooltip/tooltip.component';
import { DeckVisibilityPillComponent } from '../../../../../shared/components/deck-visibility-pill/deck-visibility-pill.component';
import { DeckHeaderEditControlComponent } from '../../../../../shared/ui/deck-header-edit-control/deck-header-edit-control.component';
import { DeckHeaderNameEditorComponent } from '../../../../../shared/ui/deck-header-name-editor/deck-header-name-editor.component';

@Component({
  selector: 'app-dashboard-page-context',
  imports: [RuntimeTranslatePipe, LucideAngularModule, BackButtonComponent, BracketPillComponent, CzButtonDirective, HeroRuleComponent, PlayerInfoComponent, TextFitDirective, TooltipComponent, DeckVisibilityPillComponent, DeckHeaderEditControlComponent, DeckHeaderNameEditorComponent],
  templateUrl: './dashboard-page-context.component.html',
  styleUrl: './dashboard-page-context.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DashboardPageContextComponent {
  readonly header = input<PageHeaderState | null>(null);
  readonly backAction = computed<PageHeaderAction | null>(() => (
    this.header()?.actions?.find((action) => action.isBack) ?? null
  ));
  readonly visibleActions = computed<readonly PageHeaderAction[]>(() => (
    this.header()?.actions?.filter((action) => !action.isBack) ?? []
  ));
}
