import {
  ChangeDetectionStrategy, Component, DestroyRef, ElementRef, HostListener, NgZone, afterNextRender, computed, inject, signal, viewChild,
} from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';
import { RuntimeTranslatePipe } from '../../../../../core/localization/runtime-translate.pipe';
import { CardFaceImageComponent } from '../../../../../shared/components/card-face-image/card-face-image.component';
import { CardFaceToggleButtonComponent } from '../../../../../shared/components/card-face-toggle-button/card-face-toggle-button.component';
import { Card } from '../../../../../core/models/card.model';
import { hasAlternateCardFace } from '../../../../../shared/utils/card-faces';
import { isLandscapeCardFace } from '../../../../../shared/utils/card-reading-orientation';
import { CzButtonDirective } from '../../../../../shared/ui/button/button.directive';
import { GameChangerIconComponent } from '../../../../../shared/ui/game-changer-icon/game-changer-icon.component';
import { PlaytestButtonComponent } from '../../../../../shared/ui/playtest-button/playtest-button.component';
import { PlaytestLaunchService } from '../../../../game/playtest/playtest-launch.service';
import { DeviceProfileService } from '../../../../../shared/services/device-profile.service';
import { DECK_ANALYSIS_STORE } from '../deck-analysis-store.token';
import { type OpeningHandCard } from '../../../models/deck-editor.models';
import { OPENING_HAND_GAP, openingHandCardWidth, openingHandColumns, openingHandExpansionSpaceRatio } from './opening-hand-layout';
import { animateOpeningHand, clearOpeningHandMotion } from './opening-hand-motion';

type HandAnimationPhase = 'idle' | 'collecting' | 'dealing';
const HOVER_DEBOUNCE_MS = 100;

@Component({
  selector: 'app-deck-opening-hand-panel',
  imports: [RuntimeTranslatePipe, LucideAngularModule, CzButtonDirective, CardFaceImageComponent, CardFaceToggleButtonComponent, GameChangerIconComponent, PlaytestButtonComponent],
  templateUrl: './deck-opening-hand-panel.component.html',
  styleUrl: './deck-opening-hand-panel.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckOpeningHandPanelComponent {
  readonly store = inject(DECK_ANALYSIS_STORE);
  private readonly playtest = inject(PlaytestLaunchService);

  openPlaytest(): void {
    const deck = this.store.deck();
    if (deck) this.playtest.configure(deck, this.store.tokens?.() ?? [], this.store.unresolvedTokens?.() ?? [], this.store.cachedImageUrls?.());
  }
  readonly animationPhase = signal<HandAnimationPhase>('idle');
  readonly activeCardId = signal<string | null>(null);
  private readonly flippedCards = signal<ReadonlySet<string>>(new Set());
  private readonly collectingHand = signal<readonly OpeningHandCard[] | null>(null);
  readonly visibleHand = computed(() => this.collectingHand() ?? this.store.openingHand());
  readonly gap = OPENING_HAND_GAP;
  private readonly device = inject(DeviceProfileService);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly destroyRef = inject(DestroyRef);
  private readonly zone = inject(NgZone);
  private readonly handList = viewChild<ElementRef<HTMLElement>>('handList');
  private readonly listWidth = signal(0);
  private readonly handCards = computed(() => this.visibleHand().map((entry) => {
      const frontLandscape = isLandscapeCardFace(entry.card, 0);
      const backLandscape = isLandscapeCardFace(entry.card, 1);
      const hasAlternateFace = hasAlternateCardFace(entry.card);
      return { ...entry, hasAlternateFace, frontLandscape, backLandscape };
  }));
  private readonly hasLandscapeCards = computed(() =>
    this.handCards().some((card) => card.frontLandscape || (card.hasAlternateFace && card.backLandscape)));
  readonly edgeSpaceRatio = computed(() => openingHandExpansionSpaceRatio(this.hasLandscapeCards()));
  readonly columns = computed(() => openingHandColumns(this.listWidth(), this.hasLandscapeCards()));
  readonly cardWidth = computed(() => openingHandCardWidth(this.listWidth(), this.columns(), this.hasLandscapeCards()));
  readonly handRows = computed(() => {
    const cards = this.handCards();
    const columns = this.columns();
    return Array.from({ length: Math.ceil(cards.length / columns) }, (_, index) =>
      cards.slice(index * columns, (index + 1) * columns));
  });

  isCardFlipped(id: string): boolean {
    return this.flippedCards().has(id);
  }

  setCardFace(id: string, flipped: boolean): void {
    this.flippedCards.update((current) => {
      const next = new Set(current);
      if (flipped) next.add(id);
      else next.delete(id);
      return next;
    });
    if (this.activeCardId() === id) {
      const card = this.handCards().find((entry) => entry.id === id);
      const list = this.handList()?.nativeElement;
      if (card && list) {
        const reducedMotion = list.ownerDocument.defaultView?.matchMedia?.('(prefers-reduced-motion: reduce)').matches === true;
        this.zone.runOutsideAngular(() => animateOpeningHand(list, id, reducedMotion, flipped ? card.backLandscape : card.frontLandscape));
      }
    }
  }

  visibleCardName(card: Card, id: string): string {
    const name = this.store.displayCardName(card);
    if (!hasAlternateCardFace(card)) return name;
    const index = this.isCardFlipped(id) ? 1 : 0;
    return card.cardFaces?.[index]?.name?.trim() || name.split(/\s*\/\/\s*/)[index]?.trim() || name;
  }

  clearCardFocus(event: FocusEvent, id: string): void {
    const card = event.currentTarget as HTMLElement;
    if (!(event.relatedTarget instanceof Node) || !card.contains(event.relatedTarget)) {
      this.clearCard(id);
    }
  }
  private phaseTimeout: ReturnType<typeof setTimeout> | null = null;
  private hoverTimeout: ReturnType<typeof setTimeout> | null = null;
  private pendingHoverId: string | null = null;

  constructor() {
    let observer: ResizeObserver | null = null;
    let stopHoverListeners: (() => void) | null = null;
    afterNextRender(() => {
      const list = this.handList()?.nativeElement;
      if (!list) {
        return;
      }
      this.updateListWidth();
      if (typeof ResizeObserver !== 'undefined') {
        observer = new ResizeObserver(() => this.updateListWidth());
        observer.observe(list);
      }
      this.zone.runOutsideAngular(() => {
        const onMove = (event: PointerEvent): void => {
          const row = event.target instanceof Element ? event.target.closest<HTMLElement>('.opening-hand-row') : null;
          if (row && list.contains(row)) {
            this.hoverRow(event, row);
          } else {
            this.leaveRow(event);
          }
        };
        const onLeave = (event: PointerEvent): void => this.leaveRow(event);
        list.addEventListener('pointermove', onMove, { passive: true });
        list.addEventListener('pointerleave', onLeave);
        stopHoverListeners = () => {
          list.removeEventListener('pointermove', onMove);
          list.removeEventListener('pointerleave', onLeave);
        };
      });
    });
    this.destroyRef.onDestroy(() => {
      observer?.disconnect();
      stopHoverListeners?.();
      this.clearPhaseTimeout();
      this.cancelHover();
      const list = this.handList()?.nativeElement;
      if (list) {
        clearOpeningHandMotion(list);
      }
    });
  }

  @HostListener('window:resize')
  updateListWidth(): void {
    const list = this.handList()?.nativeElement;
    if (list) {
      const width = list.getBoundingClientRect().width;
      if (width !== this.listWidth()) {
        this.cancelHover();
        this.activeCardId.set(null);
        clearOpeningHandMotion(list);
        this.listWidth.set(width);
      }
    }
  }

  @HostListener('document:pointerdown', ['$event'])
  dismissCardOutside(event: PointerEvent): void {
    const target = event.target;
    if (!(target instanceof Element) || !this.host.nativeElement.contains(target) || !target.closest('.opening-hand-card')) {
      this.cancelHover();
      this.activateCard(null);
    }
  }

  hoverRow(event: PointerEvent, row: HTMLElement): void {
    if (event.pointerType !== 'mouse' || !this.device.hasHover() || this.animationPhase() !== 'idle') {
      return;
    }
    const cards = Array.from(row.querySelectorAll<HTMLElement>('.opening-hand-card'));
    let nearest: string | null = null;
    let distance = Infinity;
    for (const card of cards) {
      // The button stays in its grid position while its visual is animated.
      const bounds = card.getBoundingClientRect();
      const offset = Math.abs(event.clientX - (bounds.left + bounds.width / 2));
      const landscape = card.classList.contains('opening-hand-card--landscape');
      const activeHalfWidth = bounds.width * (0.5 + openingHandExpansionSpaceRatio(landscape));
      if (card.dataset['cardId'] === this.activeCardId() && offset <= activeHalfWidth) {
        nearest = this.activeCardId();
        break;
      }
      if (offset < distance) {
        distance = offset;
        nearest = card.dataset['cardId'] ?? null;
      }
    }
    this.scheduleHover(nearest);
  }

  leaveRow(event: PointerEvent): void {
    if (event.pointerType === 'mouse' && this.device.hasHover()) {
      this.scheduleHover(null);
    }
  }

  focusCard(event: FocusEvent, id: string): void {
    if ((event.target as HTMLElement).matches(':focus-visible')) {
      this.cancelHover();
      this.activateCard(id);
    }
  }

  clickCard(event: MouseEvent, id: string): void {
    const pointerType = (event as PointerEvent).pointerType;
    if (this.device.hasHover() && event.detail > 0 && pointerType !== 'touch') {
      return;
    }
    this.cancelHover();
    this.activateCard(this.activeCardId() === id ? null : id);
  }

  clearCard(id: string): void {
    if (this.activeCardId() === id) {
      this.cancelHover();
      this.activateCard(null);
    }
  }

  drawNewHand(): void {
    this.cancelHover();
    this.activateCard(null);
    const previousHand = this.visibleHand();
    const alreadyCollecting = this.animationPhase() === 'collecting';
    this.store.drawOpeningHand();

    if (typeof window !== 'undefined' && window.matchMedia?.('(prefers-reduced-motion: reduce)').matches) {
      this.clearPhaseTimeout();
      this.collectingHand.set(null);
      this.flippedCards.set(new Set());
      this.animationPhase.set('idle');
      return;
    }

    // Keep the outgoing cards visible until their animation ends. Every click
    // still draws immediately, including clicks during an existing animation.
    if (alreadyCollecting) {
      return;
    }

    if (previousHand.length === 0) {
      this.showDrawnHand();
      return;
    }

    this.collectingHand.set(previousHand);
    this.startPhase('collecting');
  }

  onCardAnimationEnd(event: AnimationEvent, index: number): void {
    if (event.target !== event.currentTarget || index !== this.visibleHand().length - 1) {
      return;
    }

    const phase = this.animationPhase();
    if ((phase === 'collecting' && event.animationName === 'collect-hand-card') ||
        (phase === 'dealing' && event.animationName === 'deal-hand-card')) {
      this.finishPhase();
    }
  }

  private startPhase(phase: Exclude<HandAnimationPhase, 'idle'>): void {
    this.clearPhaseTimeout();
    this.animationPhase.set(phase);
    // Recover if an animation is interrupted or its element is removed.
    this.phaseTimeout = setTimeout(() => this.finishPhase(), 1000);
  }

  private scheduleHover(id: string | null): void {
    if (this.hoverTimeout !== null && this.pendingHoverId === id) {
      return;
    }
    this.cancelHover();
    if (this.activeCardId() === id) {
      return;
    }
    this.pendingHoverId = id;
    this.zone.runOutsideAngular(() => {
      this.hoverTimeout = setTimeout(() => {
        this.hoverTimeout = null;
        this.zone.run(() => this.activateCard(id));
      }, HOVER_DEBOUNCE_MS);
    });
  }

  private cancelHover(): void {
    if (this.hoverTimeout !== null) {
      clearTimeout(this.hoverTimeout);
      this.hoverTimeout = null;
    }
    this.pendingHoverId = null;
  }

  private activateCard(id: string | null): void {
    if (this.activeCardId() === id) {
      return;
    }
    this.activeCardId.set(id);
    const list = this.handList()?.nativeElement;
    if (list) {
      const reducedMotion = typeof window !== 'undefined' && window.matchMedia?.('(prefers-reduced-motion: reduce)').matches === true;
      this.zone.runOutsideAngular(() => animateOpeningHand(list, id, reducedMotion));
    }
  }

  private finishPhase(): void {
    this.clearPhaseTimeout();
    if (this.animationPhase() === 'collecting') {
      this.showDrawnHand();
    } else {
      this.animationPhase.set('idle');
    }
  }

  private showDrawnHand(): void {
    this.collectingHand.set(null);
    this.flippedCards.set(new Set());
    if (this.store.openingHand().length > 0) {
      this.startPhase('dealing');
    } else {
      this.animationPhase.set('idle');
    }
  }

  private clearPhaseTimeout(): void {
    if (this.phaseTimeout !== null) {
      clearTimeout(this.phaseTimeout);
      this.phaseTimeout = null;
    }
  }
}
