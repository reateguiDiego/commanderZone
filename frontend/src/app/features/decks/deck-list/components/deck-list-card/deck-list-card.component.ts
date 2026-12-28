import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  HostListener,
  computed,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { LucideAngularModule } from 'lucide-angular';
import { type Deck } from '../../../../../core/models/deck.model';
import { DeckBracketLabel } from '../../../../../core/models/deck-analysis.model';
import { RuntimeTranslatePipe } from '../../../../../core/localization/runtime-translate.pipe';
import { ManaSymbolsComponent } from '../../../../../shared/mana/mana-symbols/mana-symbols.component';
import { DeckStatusComponent } from '../../../../../shared/components/deck-status/deck-status.component';
import { BracketLabelPillComponent } from '../../../../../shared/ui/bracket-label-pill/bracket-label-pill.component';
import { DeckVisibilityPillComponent } from '../../../../../shared/components/deck-visibility-pill/deck-visibility-pill.component';
import { DeviceProfileService } from '../../../../../shared/services/device-profile.service';

export type DeckListCardMetricsMode = 'none' | 'owner' | 'community';

@Component({
  selector: 'app-deck-list-card',
  imports: [
    NgTemplateOutlet,
    LucideAngularModule,
    RuntimeTranslatePipe,
    ManaSymbolsComponent,
    DeckStatusComponent,
    BracketLabelPillComponent,
    DeckVisibilityPillComponent,
  ],
  templateUrl: './deck-list-card.component.html',
  styleUrl: './deck-list-card.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckListCardComponent {
  readonly deck = input.required<Deck>();
  readonly deckHref = input<string | null>(null);
  readonly commanderBackground = input<string | null>(null);
  readonly secondaryCommanderBackground = input<string | null>(null);
  readonly colorIdentity = input<readonly string[] | null>(null);
  readonly hasCommanderArt = input(false);
  readonly hasDualCommanderArt = input(false);
  readonly hasIssues = input(false);
  readonly issueTooltip = input('');
  readonly metricsMode = input<DeckListCardMetricsMode>('none');
  readonly bracket = input<DeckBracketLabel | null>(null);
  readonly showVisibility = input(true);
  readonly showActions = input(false);
  private readonly deviceProfile = inject(DeviceProfileService);

  readonly openDeck = output<void>();
  readonly editDeck = output<void>();
  readonly duplicateDeck = output<void>();
  readonly deleteDeck = output<void>();
  readonly actionsMenuOpen = signal(false);
  readonly canShowActions = computed(() => this.showActions() && this.deckHref() === null);
  readonly actionsAtTop = computed(() => this.canShowActions() && !this.deviceProfile.hasHover());
  readonly shouldShowVisibility = computed(() => this.showVisibility() && this.deck().valid !== false);
  readonly hasVisibleMetrics = computed(() => {
    const deck = this.deck();

    return deck.valid !== false
      && this.metricsMode() !== 'none'
      && (deck.visibility === 'public' || this.likes() > 0 || this.copies() > 0);
  });

  private readonly hostElement = inject(ElementRef<HTMLElement>);
  readonly visibleBracket = computed(() => this.deck().valid === false ? null : this.bracket());
  readonly visibleColorIdentity = computed(() => {
    const colors = this.colorIdentity();

    return colors && colors.length > 0 ? colors : null;
  });

  likes(): number {
    return this.deck().likes ?? 0;
  }

  copies(): number {
    return this.deck().copies ?? 0;
  }

  open(event: Event): void {
    this.openDeck.emit();
  }

  openLink(event: MouseEvent): void {
    if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
      return;
    }

    event.preventDefault();
    this.openDeck.emit();
  }

  toggleActionsMenu(event: MouseEvent): void {
    event.stopPropagation();
    this.actionsMenuOpen.update((isOpen) => !isOpen);
  }

  selectEditDeck(event: MouseEvent): void {
    event.stopPropagation();
    this.actionsMenuOpen.set(false);
    this.editDeck.emit();
  }

  selectDeleteDeck(event: MouseEvent): void {
    event.stopPropagation();
    this.actionsMenuOpen.set(false);
    this.deleteDeck.emit();
  }

  selectDuplicateDeck(event: MouseEvent): void {
    event.stopPropagation();
    this.actionsMenuOpen.set(false);
    this.duplicateDeck.emit();
  }

  handleActionsKeydown(event: KeyboardEvent): void {
    if (event.key === 'Enter' || event.key === ' ') {
      event.stopPropagation();
    }

    if (event.key === 'Escape' && this.actionsMenuOpen()) {
      event.preventDefault();
      event.stopPropagation();
      this.actionsMenuOpen.set(false);
      const trigger = this.hostElement.nativeElement.querySelector('.deck-card-actions-trigger') as HTMLButtonElement | null;
      trigger?.focus();
    }
  }

  closeActionsMenuOnFocusExit(event: FocusEvent): void {
    const actionsArea = event.currentTarget;

    if (actionsArea instanceof HTMLElement && event.relatedTarget instanceof Node && actionsArea.contains(event.relatedTarget)) {
      return;
    }

    this.actionsMenuOpen.set(false);
  }

  @HostListener('document:pointerdown', ['$event'])
  closeActionsMenuOnOutsidePointerDown(event: PointerEvent): void {
    if (!this.actionsMenuOpen()) {
      return;
    }

    const actionsArea = this.hostElement.nativeElement.querySelector('.deck-card-actions');

    if (!(event.target instanceof Node) || !actionsArea?.contains(event.target)) {
      this.actionsMenuOpen.set(false);
    }
  }

  @HostListener('window:scroll')
  closeActionsMenuOnPageScroll(): void {
    if (this.actionsMenuOpen()) {
      this.actionsMenuOpen.set(false);
    }
  }
}
