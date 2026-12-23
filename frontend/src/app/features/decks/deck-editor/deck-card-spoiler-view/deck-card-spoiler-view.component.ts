import { DOCUMENT, isPlatformBrowser } from '@angular/common';
import { RuntimeTranslatePipe } from '../../../../core/localization/runtime-translate.pipe';
import {
  AfterViewInit,
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  ElementRef,
  PLATFORM_ID,
  QueryList,
  ViewChildren,
  effect,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { LucideAngularModule } from 'lucide-angular';
import { Card } from '../../../../core/models/card.model';
import { type DeckCosmeticsSectionState } from '../../models/deck-editor.models';
import {
  FormatSelectComponent,
  type FormatSelectOption,
} from '../../../../shared/components/format-select/format-select.component';
import { ManaSymbolsComponent } from '../../../../shared/mana/mana-symbols/mana-symbols.component';
import { GameChangerIconComponent } from '../../../../shared/ui/game-changer-icon/game-changer-icon.component';
import { DeckCardMenuComponent } from '../deck-card-menu/deck-card-menu.component';
import { DeckCosmeticsSectionComponent } from '../deck-cosmetics-section.component';
import { type DeckCosmeticSelectionKind } from '../../components/deck-cosmetic-selection/deck-cosmetic-selection.component';
import { deckEditorDisplayGroups } from '../utils/deck-editor-display-groups';
import { runDeckFaceToggleAnimation } from '../deck-face-toggle-animation';
import { DECK_VIEW_STORE } from '../deck-view-store.token';
import { deckSectionLucideIcon } from '../deck-section-icons';
import { DeckTokenSourcesComponent } from '../deck-token-sources/deck-token-sources.component';
import { DeviceProfileService } from '../../../../shared/services/device-profile.service';
import { PreloadCardAlternateFaceDirective } from '../../../../shared/directives/preload-card-alternate-face.directive';
import { ImagePreloadQueueService, type ImagePreloadRequest } from '../../../../shared/services/image-preload-queue.service';

const MOBILE_IMAGE_BATCH_SIZE = 12;
const MOBILE_IMAGE_PRELOAD_MARGIN = '720px 0px';

@Component({
  selector: 'app-deck-card-spoiler-view',
  imports: [
    RuntimeTranslatePipe,
    LucideAngularModule,
    FormatSelectComponent,
    ManaSymbolsComponent,
    GameChangerIconComponent,
    DeckCardMenuComponent,
    DeckCosmeticsSectionComponent,
    PreloadCardAlternateFaceDirective,
    DeckTokenSourcesComponent,
  ],
  templateUrl: './deck-card-spoiler-view.component.html',
  styleUrl: './deck-card-spoiler-view.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckCardSpoilerViewComponent implements AfterViewInit {
  readonly interactive = input(true);
  readonly cardClickEnabled = input(true);
  readonly full = input(false);
  readonly cosmetics = input<DeckCosmeticsSectionState | null>(null);
  readonly headerFilterOptions = input<readonly FormatSelectOption[]>([]);
  readonly headerFilterValue = input('all');
  readonly headerFilterLabelKey = input<string | null>(null);
  readonly headerFilterName = input('spoiler-section-filter');
  readonly headerFilterValueChange = output<string>();
  readonly cosmeticsSelectionRequested = output<DeckCosmeticSelectionKind>();
  readonly store = inject(DECK_VIEW_STORE);
  private readonly device = inject(DeviceProfileService);
  readonly displayCardGroups = computed(() => deckEditorDisplayGroups(
    this.store.cardGroups(),
    this.cosmetics() !== null,
    this.device.isMobileLayout() ? 'end' : 'start',
  ));
  private readonly imagePreloadQueue = inject(ImagePreloadQueueService);
  private readonly documentRef = inject(DOCUMENT);
  private readonly destroyRef = inject(DestroyRef);
  private readonly isBrowser = isPlatformBrowser(inject(PLATFORM_ID));
  private readonly prioritizedCardIds = signal<ReadonlySet<string>>(new Set());
  private readonly preloadedImageUrls = new Set<string>();
  private readonly pendingImagePreloads = new Map<string, ImagePreloadRequest>();
  private imageObserver: IntersectionObserver | null = null;

  @ViewChildren('spoilerCard') private readonly spoilerCards!: QueryList<ElementRef<HTMLElement>>;

  constructor() {
    this.store.hideCardPreview();

    effect(() => {
      const groups = this.store.cardGroups();
      const cards = groups.flatMap((group) => group.cards);
      const progressiveLoading = this.usesProgressiveMobileLoading();
      const prioritizedCardIds = this.prioritizedCardIds();
      const cardsToLoad = progressiveLoading
        ? cards.filter((entry) => prioritizedCardIds.has(entry.id))
        : cards;

      if (cardsToLoad.length > 0) {
        this.store.ensureCardImages(cardsToLoad);
      }

      for (const token of this.displayCardGroups().flatMap((group) => group.tokenGroups ?? [])) {
        if (!progressiveLoading || prioritizedCardIds.has(token.id)) {
          this.store.ensureCardImage(token.token);
        }
      }
    });

    effect(() => {
      if (!this.usesProgressiveMobileLoading()) {
        return;
      }

      const prioritizedCardIds = this.prioritizedCardIds();
      for (const group of this.store.cardGroups()) {
        for (const entry of group.cards) {
          if (prioritizedCardIds.has(entry.id)) {
            this.preloadImage(this.store.displayCardImageUrl(entry.card));
          }
        }
      }
      for (const token of this.displayCardGroups().flatMap((group) => group.tokenGroups ?? [])) {
        if (prioritizedCardIds.has(token.id)) {
          this.preloadImage(this.store.displayCardImageUrl(token.token));
        }
      }
    });

    this.destroyRef.onDestroy(() => {
      this.imageObserver?.disconnect();
      for (const preload of this.pendingImagePreloads.values()) {
        preload.cancel();
      }
      this.pendingImagePreloads.clear();
    });
  }

  ngAfterViewInit(): void {
    if (!this.usesProgressiveMobileLoading()) {
      return;
    }

    this.syncMobileImageQueue();
    this.spoilerCards.changes
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => this.syncMobileImageQueue());
  }

  imageLoading(entryId: string): 'eager' | 'lazy' {
    return this.prioritizedCardIds().has(entryId) ? 'eager' : 'lazy';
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

  isBattleVisibleFace(card: Card): boolean {
    return (this.store.displayCardTypeLine(card) ?? '').trim().toLowerCase().startsWith('battle');
  }

  sectionIcon(groupId: string): string | null {
    return deckSectionLucideIcon(groupId);
  }

  isRowMenuOpen(entryId: string): boolean {
    return this.store.cardMenu()?.entryId === entryId;
  }

  spoilerCardName(card: Card): string {
    const name = this.store.displayCardListName(card);
    const frontName = name.split(/\s*\/\/\s*/, 1)[0].trim();

    return frontName || name;
  }

  toggleCardFace(event: MouseEvent, card: Card): void {
    event.preventDefault();
    event.stopPropagation();
    event.stopImmediatePropagation?.();
    this.store.toggleCardFace(event, card, { updatePreview: false });
    runDeckFaceToggleAnimation(event.currentTarget, 'card-image');
  }

  private usesProgressiveMobileLoading(): boolean {
    return this.isBrowser && !this.device.isDesktopLayout() && !this.device.hasHover();
  }

  private syncMobileImageQueue(): void {
    this.prioritizeCardBatch(0);
    this.observeSpoilerCards();
  }

  private observeSpoilerCards(): void {
    const Observer = this.documentRef.defaultView?.IntersectionObserver;
    if (!Observer) {
      return;
    }

    this.imageObserver?.disconnect();
    this.imageObserver = new Observer(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            this.prioritizeNextBatchNear(entry.target as HTMLElement);
          }
        }
      },
      { rootMargin: MOBILE_IMAGE_PRELOAD_MARGIN },
    );

    for (const card of this.spoilerCards) {
      this.imageObserver.observe(card.nativeElement);
    }
  }

  private prioritizeNextBatchNear(card: HTMLElement): void {
    const cards = this.spoilerCards.toArray();
    const cardIndex = cards.findIndex((item) => item.nativeElement === card);
    const queuedCount = this.prioritizedCardIds().size;

    if (cardIndex >= Math.max(0, queuedCount - 4)) {
      this.prioritizeCardBatch(queuedCount);
    }
  }

  private prioritizeCardBatch(startIndex: number): void {
    const nextBatch = this.spoilerCards
      .toArray()
      .slice(startIndex, startIndex + MOBILE_IMAGE_BATCH_SIZE)
      .map((item) => item.nativeElement.dataset['cardEntryId'])
      .filter((entryId): entryId is string => Boolean(entryId));

    if (nextBatch.length === 0) {
      return;
    }

    this.prioritizedCardIds.update((current) => new Set([...current, ...nextBatch]));
  }

  private preloadImage(url: string | null): void {
    if (!url || this.preloadedImageUrls.has(url) || this.pendingImagePreloads.has(url)) {
      return;
    }

    const preload = this.imagePreloadQueue.request(url, 'visible');
    this.pendingImagePreloads.set(url, preload);
    void preload.completed.then((loaded) => {
      if (loaded) {
        this.preloadedImageUrls.add(url);
      }
    }).finally(() => {
      if (this.pendingImagePreloads.get(url) === preload) {
        this.pendingImagePreloads.delete(url);
      }
    });
  }
}
