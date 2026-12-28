import { RuntimeTranslatePipe } from '../../../core/localization/runtime-translate.pipe';
import {
  ChangeDetectionStrategy,
  Component,
  HostListener,
  NgZone,
  OnDestroy,
  computed,
  effect,
  inject,
  signal,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { LucideAngularModule } from 'lucide-angular';
import { PageHeaderStore } from '../../../core/ui/page-header.store';
import { PlaytestLaunchService } from '../../game/playtest/playtest-launch.service';
import { LoadingStore } from '../../../core/loading/loading.store';
import { Card } from '../../../core/models/card.model';
import { isLandscapeCardFace } from '../../../shared/utils/card-reading-orientation';
import { Deck } from '../../../core/models/deck.model';
import { CardAutocompleteComponent } from '../../../shared/components/card-autocomplete/card-autocomplete.component';
import { CardDetailsModalComponent } from '../../../shared/components/card-details-modal/card-details-modal.component';
import { ManaSymbolsComponent } from '../../../shared/mana/mana-symbols/mana-symbols.component';
import { AppModalComponent } from '../../../shared/ui/app-modal/app-modal.component';
import { DeckCardImageCache } from '../data-access/deck-card-image-cache.service';
import { DeckEditorStore } from '../data-access/deck-editor.store';
import { DeckVersionsCache } from '../data-access/deck-versions-cache.service';
import { type DeckCosmeticsSectionState, type DeckCosmeticsUpdate, type DeckEditorTab } from '../models/deck-editor.models';
import { DeckValidationReportComponent } from './deck-validation-report/deck-validation-report.component';
import { DeckAnalysisPanelComponent } from './deck-analysis-panel/deck-analysis-panel.component';
import { DeckAnalysisTooltipComponent } from './deck-analysis-panel/deck-analysis-tooltip/deck-analysis-tooltip.component';
import { DeckSectionNavigationComponent } from './deck-section-navigation/deck-section-navigation.component';
import { DeckCardSpoilerViewComponent } from './deck-card-spoiler-view/deck-card-spoiler-view.component';
import { DeckCardTextViewComponent } from './deck-card-text-view/deck-card-text-view.component';
import { DeckImportModalComponent } from '../components/deck-import-modal/deck-import-modal.component';
import { DeckVersionsComponent } from '../components/deck-versions/deck-versions.component';
import { DeckCosmeticSelectionModalComponent } from '../components/deck-cosmetic-selection-modal/deck-cosmetic-selection-modal.component';
import { type DeckCosmeticSelectionKind } from '../components/deck-cosmetic-selection/deck-cosmetic-selection.component';
import { CzButtonDirective } from '../../../shared/ui/button/button.directive';
import { TabListComponent, type TabListItem } from '../../../shared/ui/tab-list/tab-list.component';
import { TooltipComponent } from '../../../shared/ui/tooltip/tooltip.component';
import { CardFaceImageComponent } from '../../../shared/components/card-face-image/card-face-image.component';
import { DECK_VIEW_STORE } from './deck-view-store.token';
import { DECK_ANALYSIS_STORE } from './deck-analysis-panel/deck-analysis-store.token';
import { deckEditorIdentifier } from '../utils/deck-route';
import { deckCommanders } from '../../../shared/utils/deck-commander';
import { bestCardArtImage } from '../../../shared/utils/card-image';

@Component({
  selector: 'app-deck-editor',
  imports: [
    RuntimeTranslatePipe,
    FormsModule,
    RouterLink,
    LucideAngularModule,
    AppModalComponent,
    CardAutocompleteComponent,
    CardDetailsModalComponent,
    ManaSymbolsComponent,
    DeckAnalysisPanelComponent,
    DeckValidationReportComponent,
    DeckAnalysisTooltipComponent,
    DeckSectionNavigationComponent,
    DeckCardSpoilerViewComponent,
    DeckCardTextViewComponent,
    DeckCosmeticSelectionModalComponent,
    DeckImportModalComponent,
    DeckVersionsComponent,
    CzButtonDirective,
    TabListComponent,
    TooltipComponent,
    CardFaceImageComponent,
  ],
  templateUrl: './deck-editor.component.html',
  styleUrl: './deck-editor.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [
    DeckCardImageCache,
    DeckEditorStore,
    DeckVersionsCache,
    { provide: DECK_VIEW_STORE, useExisting: DeckEditorStore },
    { provide: DECK_ANALYSIS_STORE, useExisting: DeckEditorStore },
  ],
})
export class DeckEditorComponent implements OnDestroy {
  readonly store = inject(DeckEditorStore);
  private readonly globalLoading = inject(LoadingStore).globalOverlayVisible;
  readonly contentLoading = computed(() => this.store.loading() || this.globalLoading());
  readonly deckCosmeticsSection = computed<DeckCosmeticsSectionState | null>(() => {
    const deck = this.store.deck();
    return deck
      ? {
          backgroundName: deck.backgroundName ?? null,
          sleevesName: deck.sleevesName ?? null,
          saving: this.store.deckCosmeticsUpdating(),
        }
      : null;
  }, {
    equal: (previous, current) => previous === current || (
      previous !== null
      && current !== null
      && previous.backgroundName === current.backgroundName
      && previous.sleevesName === current.sleevesName
      && previous.saving === current.saving
    ),
  });
  readonly actionError = signal<string | null>(null);
  readonly activeCosmeticEditor = signal<DeckCosmeticSelectionKind | null>(null);
  readonly shareCopied = signal(false);
  readonly viewModeTabItems: readonly TabListItem[] = [
    { id: 'text', label: 'shared.text.text', icon: 'list' },
    { id: 'spoiler', label: 'shared.text.spoiler', icon: 'image' },
  ];
  readonly tabItems = computed<readonly TabListItem[]>(() => {
    const items: TabListItem[] = [
      { id: 'analysis', label: 'deckBuilder.deckEditor.analysis', icon: 'bar-chart-3' },
    ];

    if (this.store.hasMissingContent()) {
      items.push({ id: 'missing', label: 'shared.text.missing', icon: 'search-x' });
    }

    items.push({ id: 'history', label: 'deckVersions.title', icon: 'git-compare-arrows' });

    return items;
  });
  private readonly pageHeader = inject(PageHeaderStore);
  private readonly playtest = inject(PlaytestLaunchService);
  private readonly router = inject(Router);
  private readonly ngZone = inject(NgZone);
  private readonly visualViewport = window.visualViewport ?? null;
  private readonly closeOverlaysOnViewportChange = () => this.closeTransientUi();
  private readonly closeOverlaysOnDocumentWheel = (event: WheelEvent) => {
    if (event.ctrlKey) {
      this.closeTransientUi();
    }
  };
  private readonly closeOverlaysOnDocumentKeydown = (event: KeyboardEvent) => {
    if ((event.ctrlKey || event.metaKey) && this.isZoomShortcut(event)) {
      this.closeTransientUi();
    }
  };
  private readonly closeOverlaysOnDocumentScroll = (event: Event) => {
    if (!this.isScrollInsideOverlay(event)) {
      this.closeTransientUi();
    }
  };
  private readonly zoomMonitorId: ReturnType<typeof setInterval>;
  private copiedShareHandle?: number;
  private zoomSignature = this.currentZoomSignature();

  constructor() {
    this.visualViewport?.addEventListener('resize', this.closeOverlaysOnViewportChange);
    this.visualViewport?.addEventListener('scroll', this.closeOverlaysOnViewportChange);
    document.addEventListener('wheel', this.closeOverlaysOnDocumentWheel, {
      capture: true,
      passive: true,
    });
    document.addEventListener('keydown', this.closeOverlaysOnDocumentKeydown, { capture: true });
    document.addEventListener('scroll', this.closeOverlaysOnDocumentScroll, {
      capture: true,
      passive: true,
    });
    this.zoomMonitorId = window.setInterval(() => this.closeOverlaysAfterZoomChange(), 150);
    effect(() => {
      const deck = this.store.deck();
      const shareCopied = this.shareCopied();
      if (!deck) {
        this.pageHeader.set(
          {
            context: 'deck-editor',
            title: 'deckBuilder.deckEditor.header.title',
            heroRule: true,
            actions: [this.backToDecksAction()],
          },
          this,
        );
        return;
      }

      const commanders = deckCommanders(deck).slice(0, 2);
      const primaryCommanderArt = commanderArtBackground(commanders[0]);
      const secondaryCommanderArt = commanderArtBackground(commanders[1]);

      this.pageHeader.set(
        {
          context: 'deck-editor',
          title: deck.name,
          playtest: this.store.loading() ? undefined : () => this.playtest.configure(
            deck, this.store.tokens(), this.store.unresolvedTokens(), this.store.cachedImageUrls(),
          ),
          commanderArt: primaryCommanderArt
            ? {
                primaryBackground: primaryCommanderArt,
                secondaryBackground: secondaryCommanderArt,
              }
            : null,
          commanderNames: commanders
            .map((commander) => commander.name.trim())
            .filter((name) => name.length > 0),
          bracket: this.store.visibleBracket(),
          heroRule: true,
          titleWarning: deck.valid === false || this.store.hasInvalidValidation()
            ? { icon: 'triangle-alert', label: 'shared.text.invalidDeck', tone: 'danger' }
            : undefined,
          deckMetrics: {
            likes: deck.likes ?? 0,
            copies: deck.copies ?? 0,
          },
          deckVisibility: deck.visibility ?? 'private',
          deckMetadataUpdating: this.store.deckMetadataUpdating(),
          deckMetadataActions: {
            updateName: (name) => this.runMetadataAction(() => this.store.updateDeckName(deck.id, name)),
            toggleVisibility: () => this.runMetadataAction(() => this.store.toggleDeckVisibility(deck.id)),
          },
          actions: [
            this.backToDecksAction(),
            {
              id: 'import-deck',
              label: 'deckBuilder.deckEditor.header.import',
              icon: 'upload',
              iconOnly: true,
              tooltip: 'deckBuilder.deckEditor.header.import',
              variant: 'primary',
              execute: () => this.store.openImportModal(),
            },
            {
              id: 'export-deck',
              label: 'deckBuilder.deckEditor.header.export',
              icon: 'file-down',
              iconOnly: true,
              tooltip: 'deckBuilder.deckEditor.header.export',
              variant: 'secondary',
              execute: () => this.store.exportDeck(deck),
            },
            ...(deck.visibility === 'public'
              ? [
                  {
                    id: 'share-deck',
                    label: 'deckBuilder.deckEditor.header.share',
                    icon: 'link',
                    iconOnly: true,
                    tooltip: 'deckBuilder.deckEditor.header.share',
                    variant: 'secondary' as const,
                    execute: () => {
                      void this.copyCommunityDeckLink(deck.id);
                    },
                  },
                ]
              : []),
          ],
          actionFeedback: shareCopied
            ? {
                message: 'deckBuilder.deckEditor.header.shareCopied',
                tone: 'success',
              }
            : null,
        },
        this,
      );
    });
  }

  @HostListener('document:click')
  handleDocumentClick(): void {
    this.closeTransientOverlays();
  }

  @HostListener('window:scroll')
  handleWindowScroll(): void {
    this.closeTransientOverlays();
  }

  @HostListener('window:resize')
  handleWindowResize(): void {
    this.zoomSignature = this.currentZoomSignature();
    this.closeTransientOverlays();
  }

  @HostListener('window:wheel', ['$event'])
  handleWindowWheel(event: WheelEvent): void {
    if (event.ctrlKey) {
      this.closeTransientOverlays();
    }
  }

  @HostListener('document:keydown', ['$event'])
  handleDocumentKeydown(event: KeyboardEvent): void {
    if ((event.ctrlKey || event.metaKey) && this.isZoomShortcut(event)) {
      this.closeTransientOverlays();
    }
  }

  selectViewMode(value: 'text' | 'spoiler'): void {
    this.store.setViewMode(value);
  }

  selectViewModeTab(value: string): void {
    if (value === 'text' || value === 'spoiler') {
      this.selectViewMode(value);
    }
  }

  selectDeckTab(tab: string): void {
    if (isDeckEditorTab(tab)) {
      this.store.activeTab.set(tab);
    }
  }

  advancedAnalysisLink(deck: Pick<Deck, 'id' | 'slug'>): readonly string[] {
    return ['/decks', deckEditorIdentifier(deck), 'analysis'];
  }

  advancedAnalysisState(deck: Deck): {
    readonly deck: Deck;
    readonly routeIdentifier: string;
  } {
    return {
      deck,
      routeIdentifier: deckEditorIdentifier(deck),
    };
  }

  isBattlePreviewCard(card: Card): boolean {
    return isLandscapeCardFace(card, this.store.isFaceFlipped(card) ? 1 : 0);
  }

  saveDeckCosmetics(cosmetics: DeckCosmeticsUpdate): void {
    const deck = this.store.deck();
    if (!deck) {
      return;
    }

    void this.runMetadataAction(() => this.store.updateDeckCosmetics(deck.id, cosmetics));
  }

  openDeckCosmeticEditor(kind: DeckCosmeticSelectionKind): void {
    if (!this.store.deckCosmeticsUpdating()) {
      this.activeCosmeticEditor.set(kind);
    }
  }

  ngOnDestroy(): void {
    if (this.copiedShareHandle !== undefined) {
      window.clearTimeout(this.copiedShareHandle);
    }
    this.visualViewport?.removeEventListener('resize', this.closeOverlaysOnViewportChange);
    this.visualViewport?.removeEventListener('scroll', this.closeOverlaysOnViewportChange);
    document.removeEventListener('wheel', this.closeOverlaysOnDocumentWheel, { capture: true });
    document.removeEventListener('keydown', this.closeOverlaysOnDocumentKeydown, { capture: true });
    document.removeEventListener('scroll', this.closeOverlaysOnDocumentScroll, { capture: true });
    window.clearInterval(this.zoomMonitorId);
    this.pageHeader.clear(this);
    this.store.destroy();
  }

  private closeTransientOverlays(): void {
    this.ngZone.run(() => this.store.closeTransientOverlays());
  }

  private async runMetadataAction(action: () => Promise<boolean>): Promise<boolean> {
    this.actionError.set(null);
    const updated = await action();
    if (!updated && this.store.metadataActionError()) {
      this.actionError.set(this.store.metadataActionError());
    }

    return updated;
  }

  private closeTransientUi(): void {
    this.closeTransientOverlays();
  }

  private closeOverlaysAfterZoomChange(): void {
    const current = this.currentZoomSignature();
    if (current === this.zoomSignature) {
      return;
    }

    this.zoomSignature = current;
    this.closeTransientOverlays();
  }

  private currentZoomSignature(): string {
    const viewport = this.visualViewport;

    return [
      window.devicePixelRatio,
      window.innerWidth,
      window.innerHeight,
      viewport?.scale ?? 1,
      viewport?.width ?? window.innerWidth,
      viewport?.height ?? window.innerHeight,
    ].join('|');
  }

  private isZoomShortcut(event: KeyboardEvent): boolean {
    return (
      ['+', '-', '=', '0'].includes(event.key) ||
      ['NumpadAdd', 'NumpadSubtract', 'Numpad0'].includes(event.code)
    );
  }

  private isScrollInsideOverlay(event: Event): boolean {
    const target = event.target;
    if (!(target instanceof Element)) {
      return false;
    }

    return Boolean(target.closest('.card-menu-popover, .card-hover-preview, .analysis-hover-list'));
  }

  private backToDecksAction() {
    return {
      id: 'back-to-decks',
      label: 'common.navigation.back',
      isBack: true,
      variant: 'secondary' as const,
      execute: () => {
        void this.router.navigate(['/decks']);
      },
    };
  }

  private async copyCommunityDeckLink(deckId: string): Promise<void> {
    try {
      this.actionError.set(null);
      const deck = this.store.deck();
      const path = deck?.canonicalPath ?? `/community/decks/${deck?.publicSlug ?? deckId}/`;
      await navigator.clipboard.writeText(`${window.location.origin}${path}`);
      this.shareCopied.set(true);
      if (this.copiedShareHandle !== undefined) {
        window.clearTimeout(this.copiedShareHandle);
      }
      this.copiedShareHandle = window.setTimeout(() => {
        this.copiedShareHandle = undefined;
        this.shareCopied.set(false);
      }, 5000);
    } catch {
      this.actionError.set('deckBuilder.deckEditor.header.shareError');
    }
  }
}

function commanderArtBackground(card: Card | undefined): string | null {
  const imageUrl = bestCardArtImage(card);
  return imageUrl ? `url("${imageUrl}")` : null;
}

function isDeckEditorTab(tab: string): tab is DeckEditorTab {
  return (
    tab === 'analysis' ||
    tab === 'missing' ||
    tab === 'history'
  );
}
