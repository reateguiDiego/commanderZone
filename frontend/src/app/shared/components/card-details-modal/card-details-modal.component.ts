import {
  afterRenderEffect,
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  ElementRef,
  inject,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import { CardsApi } from '../../../core/api/cards.api';
import { RuntimeTranslatePipe } from '../../../core/localization/runtime-translate.pipe';
import { Card, CardStrategy, CardStrategySignal } from '../../../core/models/card.model';
import { ManaTextComponent } from '../../mana/mana-text/mana-text.component';
import { ManaSymbolsComponent } from '../../mana/mana-symbols/mana-symbols.component';
import { AppModalComponent } from '../../ui/app-modal/app-modal.component';
import { GlobalLoaderComponent } from '../../ui/global-loader/global-loader.component';
import { CardFaceImageComponent } from '../card-face-image/card-face-image.component';
import { CardFaceToggleButtonComponent } from '../card-face-toggle-button/card-face-toggle-button.component';
import { cardLegalityPills, cardRulesText, isLandscapeCard } from '../../utils/card-details';
import { hasAlternateCardFace } from '../../utils/card-faces';
import { GameChangerIconComponent } from '../../ui/game-changer-icon/game-changer-icon.component';

@Component({
  selector: 'app-card-details-modal',
  imports: [
    AppModalComponent,
    CardFaceImageComponent,
    CardFaceToggleButtonComponent,
    GlobalLoaderComponent,
    ManaTextComponent,
    ManaSymbolsComponent,
    RuntimeTranslatePipe,
    RouterLink,
    GameChangerIconComponent,
  ],
  templateUrl: './card-details-modal.component.html',
  styleUrl: './card-details-modal.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CardDetailsModalComponent {
  private readonly cardsApi = inject(CardsApi);
  readonly open = input(false);
  readonly card = input<Card | null>(null);
  readonly cardName = input('');
  readonly loading = input(false);
  readonly errorKey = input<string | null>(null);
  readonly closeRequested = output<void>();
  readonly rulesText = computed(() => cardRulesText(this.card()));
  readonly legalFormatPills = computed(() => cardLegalityPills(this.card(), true));
  readonly illegalFormatPills = computed(() => cardLegalityPills(this.card(), false));
  readonly hasAlternateFace = computed(() => hasAlternateCardFace(this.card()));
  readonly hasVerticalOverflow = signal(false);
  private readonly detailsLayout = viewChild<ElementRef<HTMLElement>>('detailsLayout');
  readonly strategy = signal<CardStrategy | null>(null);
  readonly strategySignals = computed(() => {
    const labels: Record<CardStrategySignal, string> = {
      ramp: 'deckBuilder.advancedAnalysis.health.cards.ramp',
      draw: 'deckBuilder.advancedAnalysis.health.cards.draw',
      interaction: 'deckBuilder.advancedAnalysis.health.cards.interaction',
      combos: 'deckBuilder.advancedAnalysis.health.cards.combos',
    };
    return (this.strategy()?.signals ?? []).map((key) => ({ key, label: labels[key] }));
  });

  private readonly loadStrategy = effect((onCleanup) => {
    const card = this.card();
    if (!this.open() || !card?.scryfallId) {
      this.strategy.set(null);
      return;
    }

    this.strategy.set(null);
    const request = this.cardsApi.strategy(card.scryfallId).subscribe({
      next: (response) => this.strategy.set(response.strategy),
      error: () => this.strategy.set(null),
    });
    onCleanup(() => request.unsubscribe());
  });

  private readonly observeVerticalOverflow = afterRenderEffect((onCleanup) => {
    const layout = this.detailsLayout()?.nativeElement;
    const dialog = layout?.closest<HTMLElement>('[role="dialog"]');
    if (!this.open() || !layout || !dialog) {
      this.hasVerticalOverflow.set(false);
      return;
    }

    const updateOverflow = () => this.hasVerticalOverflow.set(dialog.scrollHeight > dialog.clientHeight + 1);
    updateOverflow();
    if (typeof ResizeObserver === 'undefined') {
      return;
    }

    const observer = new ResizeObserver(updateOverflow);
    observer.observe(dialog);
    observer.observe(layout);
    onCleanup(() => observer.disconnect());
  });

  isBattle(card: Card): boolean {
    return isLandscapeCard(card);
  }
}
