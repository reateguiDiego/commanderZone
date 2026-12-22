import { RuntimeTranslatePipe } from '../../../../core/localization/runtime-translate.pipe';
import { isPlatformBrowser } from '@angular/common';
import {
  afterNextRender,
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  ElementRef,
  effect,
  inject,
  Injector,
  input,
  output,
  PLATFORM_ID,
  signal,
} from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';
import { gsap } from 'gsap';
import { Card, CardFace } from '../../../../core/models/card.model';
import { DeckCard, DeckSection } from '../../../../core/models/deck.model';
import { DeckCardGroup, type DeckCosmeticsSectionState } from '../../models/deck-editor.models';
import { buildDeckTextColumns, DECK_TEXT_SPLIT_MIN_WIDTH } from './deck-text-layout';
import { deckEditorDisplayGroups } from '../utils/deck-editor-display-groups';
import { ManaSymbolsComponent } from '../../../../shared/mana/mana-symbols/mana-symbols.component';
import { MTGIconComponent } from '../../../../shared/mtg/mtg-icon/mtg-icon.component';
import { GameChangerIconComponent } from '../../../../shared/ui/game-changer-icon/game-changer-icon.component';
import { cardDisplayFace, cardFaceImage } from '../../../../shared/utils/card-faces';
import { ImagePreloadQueueService } from '../../../../shared/services/image-preload-queue.service';
import { DeckCardMenuComponent } from '../deck-card-menu/deck-card-menu.component';
import { DeckCommanderShowcaseComponent } from '../deck-commander-showcase/deck-commander-showcase.component';
import { DeckCosmeticsSectionComponent } from '../deck-cosmetics-section.component';
import { type DeckCosmeticSelectionKind } from '../../components/deck-cosmetic-selection/deck-cosmetic-selection.component';
import { DECK_VIEW_STORE } from '../deck-view-store.token';
import { deckSectionLucideIcon } from '../deck-section-icons';
import { DeckTokenSourcesComponent } from '../deck-token-sources/deck-token-sources.component';
import { DeviceProfileService } from '../../../../shared/services/device-profile.service';

const CARD_TYPE_ICONS: Readonly<Record<string, string>> = {
  artifact: 'artifact',
  battle: 'battle',
  commander: 'commander',
  creature: 'creature',
  enchantment: 'enchantment',
  instant: 'instant',
  land: 'land',
  planeswalker: 'planeswalker',
  saga: 'saga',
  sorcery: 'sorcery',
};

interface TrackedDeckCard {
  readonly quantity: number;
  readonly section: DeckSection;
}

const ROW_AURA_DURATION_MS = 10_000;
const CHANGE_EYEBROW_EXIT_DURATION_MS = 420;
const DECK_CARD_COLUMN_BREAKPOINTS = {
  twoColumns: 800,
  threeColumns: 1200,
  fourColumns: 1800,
} as const;

@Component({
  selector: 'app-deck-card-text-view',
  imports: [RuntimeTranslatePipe, LucideAngularModule, ManaSymbolsComponent, MTGIconComponent, GameChangerIconComponent, DeckCardMenuComponent, DeckCommanderShowcaseComponent, DeckCosmeticsSectionComponent, DeckTokenSourcesComponent],
  templateUrl: './deck-card-text-view.component.html',
  styleUrl: './deck-card-text-view.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckCardTextViewComponent {
  readonly interactive = input(true);
  readonly cardClickEnabled = input(true);
  readonly cosmetics = input<DeckCosmeticsSectionState | null>(null);
  readonly cosmeticsSelectionRequested = output<DeckCosmeticSelectionKind>();
  readonly store = inject(DECK_VIEW_STORE);
  private readonly device = inject(DeviceProfileService);
  private readonly responsiveColumnCount = signal(1);
  private readonly canSplitSections = signal(false);
  readonly displayCardGroups = computed(() => deckEditorDisplayGroups(
    this.store.cardGroups(),
    this.cosmetics() !== null,
    this.device.isMobileLayout() ? 'end' : 'start',
  ));
  readonly cardColumns = computed(() => buildDeckTextColumns(
    this.displayCardGroups(), this.responsiveColumnCount(), this.canSplitSections(),
  ));
  readonly layoutColumnCount = computed(() => Math.max(1, this.cardColumns().length));
  private readonly imagePreloadQueue = inject(ImagePreloadQueueService);
  private readonly destroyRef = inject(DestroyRef);
  private readonly injector = inject(Injector);
  private readonly hostElement = inject(ElementRef<HTMLElement>);
  private readonly isBrowser = isPlatformBrowser(inject(PLATFORM_ID));
  private readonly pendingFaceFlips = new Set<string>();
  private readonly auraTimers = new Map<string, Set<ReturnType<typeof setTimeout>>>();
  private readonly changeEyebrowTweens = new Map<string, gsap.core.Tween>();
  private previousDeckCards: Map<string, TrackedDeckCard> | null = null;
  readonly recentlyUpdatedEntryIds = signal<ReadonlySet<string>>(new Set());
  readonly hoveredRowEntryId = signal<string | null>(null);
  readonly pressedRowEntryId = signal<string | null>(null);

  constructor() {
    effect(() => this.trackDeckCardChanges(this.store.cardGroups()));
    if (this.isBrowser) {
      afterNextRender(() => this.observeViewportWidth(), { injector: this.injector });
    }

    this.destroyRef.onDestroy(() => {
      this.clearAuraTimers();
      for (const tween of this.changeEyebrowTweens.values()) {
        tween.kill();
      }
      this.changeEyebrowTweens.clear();
    });
  }

  showCardPreview(event: MouseEvent, card: Card, entryId?: string): void {
    this.hoveredRowEntryId.set(entryId ?? null);
    this.store.showCardPreview(event, card, event.currentTarget as HTMLElement);
  }

  hideCardPreview(): void {
    this.hoveredRowEntryId.set(null);
    this.pressedRowEntryId.set(null);
    this.store.hideCardPreview();
  }

  beginRowPress(event: PointerEvent, entryId: string): void {
    if (!this.cardClickEnabled() || event.button !== 0) {
      return;
    }

    this.pressedRowEntryId.set(entryId);
  }

  cancelRowPress(): void {
    this.pressedRowEntryId.set(null);
  }

  onCardRowClick(event: MouseEvent, entry: DeckCard): void {
    this.pressedRowEntryId.set(null);
    if (!this.cardClickEnabled()) {
      return;
    }

    this.hoveredRowEntryId.set(null);
    this.store.toggleCardMenu(event, entry);
  }

  isPreviewingRow(entryId: string, card: Card): boolean {
    return !this.store.cardMenu()
      && this.hoveredRowEntryId() === entryId
      && this.store.cardPreview()?.card.scryfallId === card.scryfallId;
  }

  isRowMenuOpen(entryId: string): boolean {
    return this.store.cardMenu()?.entryId === entryId;
  }

  stopFaceTogglePointer(event: Event): void {
    event.stopPropagation();
    event.stopImmediatePropagation?.();
  }

  stopFaceToggleContextMenu(event: MouseEvent): void {
    event.preventDefault();
    event.stopPropagation();
    event.stopImmediatePropagation?.();
  }

  groupTypeIcon(groupId: string): string | null {
    return CARD_TYPE_ICONS[groupId] ?? null;
  }

  groupLucideIcon(groupId: string): string | null {
    return deckSectionLucideIcon(groupId);
  }

  showsCardTypeLine(groupId: string): boolean {
    return groupId === 'sideboard' || groupId === 'considering';
  }

  async toggleCardFace(event: MouseEvent, card: Card): Promise<void> {
    event.preventDefault();
    event.stopPropagation();
    event.stopImmediatePropagation?.();

    if (this.pendingFaceFlips.has(card.scryfallId)) {
      return;
    }

    this.pendingFaceFlips.add(card.scryfallId);
    const nextFaceImage = cardFaceImage(card, !this.store.isFaceFlipped(card));
    const imageLoaded = nextFaceImage === null || await this.imagePreloadQueue.preload(nextFaceImage, 'interaction');
    this.pendingFaceFlips.delete(card.scryfallId);
    if (!imageLoaded) {
      return;
    }

    this.store.toggleCardFace(event, card);
  }

  displayRowName(card: Card): string {
    return card.name;
  }

  displayRowTypeLine(card: Card): string | null {
    const typeLine = this.frontFace(card)?.typeLine ?? card.typeLine;
    const [front] = (typeLine ?? '').split('//').map((part) => part.trim());

    return front || typeLine;
  }

  displayRowManaCost(card: Card): string | null {
    return this.frontFace(card)?.manaCost ?? card.manaCost;
  }

  shouldShowRowManaCost(card: Card): boolean {
    if (this.displayRowManaCost(card)) {
      return true;
    }

    return !this.normalizedFrontTypeLine(card).includes('land');
  }

  private frontFace(card: Card): CardFace | null {
    return cardDisplayFace(card, false);
  }

  private observeViewportWidth(): void {
    const updateColumnCount = (): void => {
      this.responsiveColumnCount.set(this.columnCountForWidth(window.innerWidth));
      this.canSplitSections.set(this.hostElement.nativeElement.clientWidth >= DECK_TEXT_SPLIT_MIN_WIDTH);
    };

    updateColumnCount();
    window.addEventListener('resize', updateColumnCount);
    const observer = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(updateColumnCount);
    observer?.observe(this.hostElement.nativeElement);
    this.destroyRef.onDestroy(() => {
      window.removeEventListener('resize', updateColumnCount);
      observer?.disconnect();
    });
  }

  private columnCountForWidth(width: number): number {
    if (width >= DECK_CARD_COLUMN_BREAKPOINTS.fourColumns) {
      return 4;
    }
    if (width >= DECK_CARD_COLUMN_BREAKPOINTS.threeColumns) {
      return 3;
    }
    if (width >= DECK_CARD_COLUMN_BREAKPOINTS.twoColumns) {
      return 2;
    }

    return 1;
  }

  private normalizedFrontTypeLine(card: Card): string {
    return (this.displayRowTypeLine(card) ?? '').trim().toLowerCase();
  }

  private trackDeckCardChanges(groups: DeckCardGroup[]): void {
    const currentDeckCards = new Map<string, TrackedDeckCard>();

    for (const group of groups) {
      if (group.id === 'commander') {
        continue;
      }

      for (const entry of group.cards) {
        currentDeckCards.set(entry.id, { quantity: entry.quantity, section: entry.section });
      }
    }

    if (this.previousDeckCards) {
      for (const [entryId, currentCard] of currentDeckCards) {
        const previousCard = this.previousDeckCards.get(entryId);
        if (!previousCard || previousCard.quantity !== currentCard.quantity || previousCard.section !== currentCard.section) {
          this.restartRowAura(entryId);
        }
      }
    }

    this.previousDeckCards = currentDeckCards;
  }

  private restartRowAura(entryId: string): void {
    this.clearAuraTimers(entryId);
    this.killChangeEyebrowTween(entryId);

    this.recentlyUpdatedEntryIds.update((entryIds) => {
      if (!entryIds.has(entryId)) {
        return entryIds;
      }

      const nextEntryIds = new Set(entryIds);
      nextEntryIds.delete(entryId);
      return nextEntryIds;
    });

    const timers = new Set<ReturnType<typeof setTimeout>>();
    this.auraTimers.set(entryId, timers);

    const restartTimer = setTimeout(() => {
      if (this.auraTimers.get(entryId) !== timers) {
        return;
      }

      timers.delete(restartTimer);
      this.recentlyUpdatedEntryIds.update((entryIds) => new Set(entryIds).add(entryId));
      afterNextRender(() => this.animateChangeEyebrow(entryId, 'enter'), { injector: this.injector });

      const fadeOutTimer = setTimeout(() => {
        if (this.auraTimers.get(entryId) === timers) {
          this.animateChangeEyebrow(entryId, 'exit');
        }
      }, ROW_AURA_DURATION_MS - CHANGE_EYEBROW_EXIT_DURATION_MS);
      timers.add(fadeOutTimer);

      const expiryTimer = setTimeout(() => {
        if (this.auraTimers.get(entryId) !== timers) {
          return;
        }

        this.recentlyUpdatedEntryIds.update((entryIds) => {
          const nextEntryIds = new Set(entryIds);
          nextEntryIds.delete(entryId);
          return nextEntryIds;
        });
        this.killChangeEyebrowTween(entryId);
        this.auraTimers.delete(entryId);
      }, ROW_AURA_DURATION_MS);
      timers.add(expiryTimer);
    }, 0);

    timers.add(restartTimer);
  }

  private animateChangeEyebrow(entryId: string, direction: 'enter' | 'exit'): void {
    if (!this.isBrowser) {
      return;
    }

    const eyebrow = this.findChangeEyebrow(entryId);
    if (!eyebrow) {
      return;
    }

    this.killChangeEyebrowTween(entryId);
    const onComplete = (): void => {
      this.changeEyebrowTweens.delete(entryId);
    };
    const tween = direction === 'enter'
      ? gsap.fromTo(eyebrow, { autoAlpha: 0, y: -5, scale: 0.99 }, {
        autoAlpha: 1,
        y: 0,
        scale: 1,
        duration: 0.42,
        ease: 'power2.out',
        overwrite: 'auto',
        onComplete,
      })
      : gsap.to(eyebrow, {
        autoAlpha: 0,
        y: -3,
        duration: CHANGE_EYEBROW_EXIT_DURATION_MS / 1000,
        ease: 'power1.in',
        overwrite: 'auto',
        onComplete,
      });

    this.changeEyebrowTweens.set(entryId, tween);
  }

  private findChangeEyebrow(entryId: string): HTMLElement | null {
    const host = this.hostElement.nativeElement as HTMLElement;
    const rows = host.querySelectorAll<HTMLElement>('[data-deck-entry-id]');
    for (const row of rows) {
      if (row.dataset['deckEntryId'] === entryId) {
        return row.querySelector<HTMLElement>('.deck-card-change-eyebrow');
      }
    }

    return null;
  }

  private killChangeEyebrowTween(entryId: string): void {
    this.changeEyebrowTweens.get(entryId)?.kill();
    this.changeEyebrowTweens.delete(entryId);
  }

  private clearAuraTimers(entryId?: string): void {
    const entryIds = entryId ? [entryId] : [...this.auraTimers.keys()];
    for (const currentEntryId of entryIds) {
      const timers = this.auraTimers.get(currentEntryId);
      if (!timers) {
        continue;
      }

      for (const timer of timers) {
        clearTimeout(timer);
      }
      this.auraTimers.delete(currentEntryId);
    }
  }
}
