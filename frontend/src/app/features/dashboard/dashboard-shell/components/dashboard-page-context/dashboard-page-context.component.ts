import { RuntimeTranslatePipe } from '../../../../../core/localization/runtime-translate.pipe';
import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, input, viewChild } from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';
import { PageHeaderAction, PageHeaderState } from '../../../../../core/ui/page-header.store';
import { BackButtonComponent } from '../../../../../shared/ui/back-button/back-button.component';
import { BracketPillComponent } from '../../../../../shared/ui/bracket-pill/bracket-pill.component';
import { CzButtonDirective } from '../../../../../shared/ui/button/button.directive';
import { HeroRuleComponent } from '../../../../../shared/ui/hero-rule/hero-rule.component';
import { PlayerInfoComponent } from '../../../../../shared/ui/player-info/player-info.component';
import { TextFitDirective } from '../../../../../shared/ui/text-fit/text-fit.directive';
import { TooltipComponent } from '../../../../../shared/ui/tooltip/tooltip.component';
import { DeckStatusComponent } from '../../../../../shared/components/deck-status/deck-status.component';
import { DeckVisibilityPillComponent } from '../../../../../shared/components/deck-visibility-pill/deck-visibility-pill.component';
import { DeckHeaderEditControlComponent } from '../../../../../shared/ui/deck-header-edit-control/deck-header-edit-control.component';
import { DeckHeaderNameEditorComponent } from '../../../../../shared/ui/deck-header-name-editor/deck-header-name-editor.component';
import { isPlaytestAvailable, PlaytestButtonComponent } from '../../../../../shared/ui/playtest-button/playtest-button.component';
import { DeviceProfileService } from '../../../../../shared/services/device-profile.service';

@Component({
  selector: 'app-dashboard-page-context',
  imports: [NgTemplateOutlet, RuntimeTranslatePipe, LucideAngularModule, BackButtonComponent, BracketPillComponent, CzButtonDirective, HeroRuleComponent, PlayerInfoComponent, TextFitDirective, TooltipComponent, DeckStatusComponent, DeckVisibilityPillComponent, DeckHeaderEditControlComponent, DeckHeaderNameEditorComponent, PlaytestButtonComponent],
  templateUrl: './dashboard-page-context.component.html',
  styleUrls: [
    './dashboard-page-context.component.scss',
    './dashboard-page-context.deck-editor-mobile.scss',
    './dashboard-page-context.deck-art.scss',
    './dashboard-page-context.cards-mobile.scss',
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DashboardPageContextComponent {
  private readonly device = inject(DeviceProfileService);
  readonly canShowPlaytest = computed(() => isPlaytestAvailable(this.device));
  readonly isMobileHeader = computed(() => {
    const width = this.device.profile().width;
    return width > 0 && width <= 720;
  });
  readonly header = input<PageHeaderState | null>(null);
  readonly deckNameEditor = viewChild(DeckHeaderNameEditorComponent);
  readonly backAction = computed<PageHeaderAction | null>(() => (
    this.header()?.actions?.find((action) => action.isBack) ?? null
  ));
  readonly visibleActions = computed<readonly PageHeaderAction[]>(() => (
    this.header()?.actions?.filter((action) => !action.isBack) ?? []
  ));
}
