import { HttpErrorResponse } from '@angular/common/http';
import { DestroyRef, Injectable, NgZone, computed, inject, signal } from '@angular/core';
import { TranslateService } from '@ngx-translate/core';
import { ActivatedRoute, Router } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { CardsApi, CardSearchFilters } from '../../../core/api/cards.api';
import { DecksApi } from '../../../core/api/decks.api';
import { LoadingStore } from '../../../core/loading/loading.store';
import { ContentSafetyService } from '../../../core/content-safety/content-safety.service';
import { AppShellI18nService } from '../../../core/localization/app-shell-i18n.service';
import { runtimeTranslationFallback } from '../../../core/localization/runtime-translate.pipe';
import { SUPPORTED_CARD_LANGUAGE_CODES, SupportedCardLanguageCode } from '../../../core/localization/language-preferences';
import { LanguagePreferencesService } from '../../../core/localization/language-preferences.service';
import { MissingDeckCard } from '../../../core/models/api-responses.model';
import { Card, CardFace } from '../../../core/models/card.model';
import { CommanderValidation, Deck, DeckCard, DeckEditorTokensResponse, DeckSection, DeckToken, DeckVisibility, UnresolvedDeckToken } from '../../../core/models/deck.model';
import { DeckBracketEstimate } from '../../../core/models/deck-analysis.model';
import { NotFoundNavigationService } from '../../../core/routing/not-found-navigation.service';
import { ImagePreloadQueueService } from '../../../shared/services/image-preload-queue.service';
import { DeckCardImageCache } from './deck-card-image-cache.service';
import { DeckHistoryEntry, DeckHistoryStore } from './deck-history.store';
import { MissingCardsStore } from './missing-cards.store';
import { DeckAnalysisService } from '../services/deck-analysis.service';
import { DeckImportExportService, DecklistEntry } from '../services/deck-import-export.service';
import { DeckViewModePreferenceService } from '../services/deck-view-mode-preference.service';
import { normalizedCardTypeLine, resolveCardTypeLine, resolvedDeckCardTypeLine } from '../utils/deck-card-type-line';
import { balanceDeckCardColumns, deckCardGroupColumnWeight } from '../utils/deck-card-column-layout';
import { deckEditorIdentifier } from '../utils/deck-route';
import { manaSourceProfilesForIdentity, type ManaSourceColor } from '../utils/deck-mana-source-profiles';
import { manaSourceCardsByColor } from '../utils/deck-mana-source-cards';
import { AnalysisHoverDismiss } from '../utils/analysis-hover-dismiss';
import { bestCardArtImage, bestCardFaceImage } from '../../../shared/utils/card-image';
import { cardDisplayFace, hasAlternateCardFace } from '../../../shared/utils/card-faces';
import { isLandscapeCardFace } from '../../../shared/utils/card-reading-orientation';
import { deckCommanders } from '../../../shared/utils/deck-commander';
import { shuffleItems } from '../../../shared/utils/shuffle-items';
import {
  CardMenuState,
  CardPreviewState,
  DeckCosmeticsUpdate,
  DeckCardColumn,
  DeckCardGroup,
  DeckEditorTab,
  DeckEditorViewMode,
  DeckValidationStatus,
  HoverListState,
  DeckImportResult,
  MissingCardItem,
  MissingSearchResult,
  OpeningHandCard,
  PrintVersionGroup,
  PointerPosition,
} from '../models/deck-editor.models';
import { DeckAnalysisStore } from '../deck-editor/deck-analysis-panel/deck-analysis-store.token';

const CARD_TYPE_GROUPS = [
  { id: 'planeswalker', title: 'shared.text.planeswalkers', type: 'planeswalker' },
  { id: 'battle', title: 'community.deckViewer.groups.battle', type: 'battle' },
  { id: 'creature', title: 'shared.text.creatures', type: 'creature' },
  { id: 'instant', title: 'shared.text.instants', type: 'instant' },
  { id: 'sorcery', title: 'shared.text.sorceries', type: 'sorcery' },
  { id: 'enchantment', title: 'shared.text.enchantments', type: 'enchantment' },
  { id: 'artifact', title: 'shared.text.artifacts', type: 'artifact' },
  { id: 'land', title: 'shared.text.lands', type: 'land' },
] as const;

const GROUPS: Array<{ id: string; title: string; matcher: (entry: DeckCard) => boolean }> = [
  { id: 'commander', title: 'shared.text.commander', matcher: (entry) => entry.section === 'commander' },
  ...CARD_TYPE_GROUPS.map((group) => ({
    id: group.id,
    title: group.title,
    matcher: (entry: DeckCard) => hasMaindeckType(entry, group.type),
  })),
];
const NON_PLAYABLE_CARD_GROUP_IDS = new Set(['sideboard', 'considering', 'tokens']);
const DECK_TEXT_VIEW_TARGET_COLUMN_WEIGHT = 42;
const DECK_TEXT_VIEW_MAX_COLUMNS = 2;
const CARD_MENU_WIDTH = 300;
const CARD_MENU_HEIGHT = 390;
const CARD_MENU_IMAGE_PREVIEW_WIDTH = 224;
const CARD_MENU_POPOVER_GAP = 12;
const MISSING_CARD_SEARCH_LIMIT = 60;
const UUID_IDENTIFIER_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;

interface ToggleCardFaceOptions {
  readonly updatePreview?: boolean;
}

@Injectable()
export class DeckEditorStore implements DeckAnalysisStore {
  private readonly destroyRef = inject(DestroyRef);
  private readonly loadingStore = inject(LoadingStore);
  private readonly translate = inject(TranslateService, { optional: true });
  private readonly decksApi = inject(DecksApi);
  private readonly contentSafety = inject(ContentSafetyService);
  private readonly cardsApi = inject(CardsApi);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly notFoundNavigation = inject(NotFoundNavigationService);
  private readonly zone = inject(NgZone);
  private readonly languagePreferences = inject(LanguagePreferencesService);
  private readonly i18n = inject(AppShellI18nService);
  private readonly importExport = inject(DeckImportExportService);
  private readonly analysisService = inject(DeckAnalysisService);
  private validationRequest = 0;
  private validationTimer: ReturnType<typeof setTimeout> | null = null;
  private readonly historyStore = inject(DeckHistoryStore);
  private readonly imageCache = inject(DeckCardImageCache);
  readonly cachedImageUrls = this.imageCache.imageUrls;
  private readonly imagePreloadQueue = inject(ImagePreloadQueueService);
  private readonly viewModePreference = inject(DeckViewModePreferenceService);
  readonly missingStore = inject(MissingCardsStore);

  readonly deck = signal<Deck | null>(null);
  readonly loading = signal(true);
  readonly error = signal<string | null>(null);
  readonly metadataActionError = signal<string | null>(null);
  readonly deckMetadataUpdating = signal(false);
  readonly deckCosmeticsUpdating = signal(false);
  readonly maxDeckNameLength = 20;
  readonly missing = signal<string[]>([]);
  readonly missingSourceEntries = signal<MissingDeckCard[]>([]);
  readonly missingSearch = signal<MissingSearchResult | null>(null);
  readonly missingAddTarget = signal<string | null>(null);
  readonly tokens = signal<DeckToken[]>([]);
  readonly unresolvedTokens = signal<UnresolvedDeckToken[]>([]);
  readonly importResult = signal<DeckImportResult | null>(null);
  readonly importFileLoading = signal(false);
  readonly importFileError = signal<string | null>(null);
  readonly importSubmitting = signal(false);
  readonly existingCardCount = computed(() =>
    (this.deck()?.cards ?? []).reduce((total, entry) => total + entry.quantity, 0),
  );
  readonly validation = signal<CommanderValidation | null>(null);
  readonly validationStatus = signal<DeckValidationStatus>('idle');
  readonly invalidValidationCardIds = computed<ReadonlySet<string>>(() => {
    const result = this.validation();
    return new Set(result?.errors.flatMap((issue) => issue.deckCardIds ?? []) ?? []);
  });
  readonly hasInvalidValidation = computed(() => (
    this.validationStatus() === 'ready' && this.validation()?.valid === false
  ));
  readonly bracket = signal<DeckBracketEstimate | null>(null);
  readonly visibleBracket = computed(() => this.deck()?.valid === false ? null : this.bracket());
  readonly activeTab = signal<DeckEditorTab>('analysis');
  readonly viewMode = computed<DeckEditorViewMode>(() => this.viewModePreference.mode() ?? 'text');
  readonly importModalOpen = signal(false);
  readonly restoreModalOpen = signal(false);
  readonly clearHistoryModalOpen = signal(false);
  readonly detailsCard = signal<Card | null>(null);
  readonly printVersionModalOpen = signal(false);
  readonly printVersionEntry = signal<DeckCard | null>(null);
  readonly printVersionInitialCard = signal<Card | null>(null);
  readonly printVersionOptions = signal<Card[]>([]);
  readonly selectedPrintVersion = signal<Card | null>(null);
  readonly loadingPrintVersions = signal(false);
  readonly savingPrintVersionId = signal<string | null>(null);
  readonly printVersionSelectionError = signal<string | null>(null);
  readonly canSavePrintVersion = computed(() => {
    const selected = this.selectedPrintVersion();
    return !!selected && !this.savingPrintVersionId() && !this.isCurrentPrintVersion(selected);
  });
  readonly restoreTarget = signal<DeckHistoryEntry | null>(null);
  readonly history = signal<DeckHistoryEntry[]>([]);
  readonly cardPreview = signal<CardPreviewState | null>(null);
  readonly hoverList = signal<HoverListState | null>(null);
  private readonly hoverDismiss = new AnalysisHoverDismiss();
  readonly cardMenu = signal<CardMenuState | null>(null);
  readonly collapsedGroups = signal<Set<string>>(new Set(['sideboard', 'considering', 'tokens']));
  readonly flippedFaces = signal<Record<string, boolean>>({});
  readonly openingHand = signal<OpeningHandCard[]>([]);
  readonly mainCards = computed(() => this.cardsBySection('main'));
  readonly commanderCards = computed(() => this.cardsBySection('commander'));
  readonly sideboardCards = computed(() => sortSideboardCards(this.cardsBySection('sideboard')));
  readonly playableCardCount = computed(() => (this.deck()?.cards ?? [])
    .filter((entry) => isPlayableDeckEntry(entry))
    .reduce((total, entry) => total + entry.quantity, 0));
  /** @deprecated Use playableCardCount for the deck editor summary. */
  readonly totalCards = this.playableCardCount;
  readonly analysis = computed(() => this.analysisService.analyze(this.deck()));
  readonly hasMissingContent = computed(() => (
    this.missingItems().length > 0
    || this.missingSearch() !== null
    || this.missingStore.watchlist().length > 0
  ));
  readonly visibleActiveTab = computed<DeckEditorTab>(() => {
    const activeTab = this.activeTab();

    if (activeTab === 'missing' && !this.hasMissingContent()) {
      return 'analysis';
    }

    return activeTab;
  });
  readonly typeMetrics = computed(() => {
    const analysis = this.analysis();
    return [
      analysis.lands,
      analysis.planeswalkers,
      analysis.creatures,
      analysis.instants,
      analysis.sorceries,
      analysis.enchantments,
      analysis.artifacts,
    ];
  });
  readonly utilityMetrics = computed(() => {
    const analysis = this.analysis();
    return [analysis.ramp, analysis.draw, analysis.removal, analysis.wipes, analysis.tutors, analysis.recursion, analysis.protection];
  });
  readonly visibleTypeMetrics = computed(() => this.typeMetrics().filter((metric) => metric.count > 0));
  readonly visibleUtilityMetrics = computed(() => this.utilityMetrics().filter((metric) => metric.count > 0));
  readonly manaSourceProfiles = computed(() => this.buildManaSourceProfiles());
  private readonly manaSourceData = computed(() => {
    const colors = this.deckColorIdentity();
    const entries = (this.deck()?.cards ?? [])
      .filter((entry) => entry.section === 'main' && this.isManaSourceCard(entry));
    return manaSourceCardsByColor(entries, (entry) => this.manaSourceColors(entry, colors), (card) => this.displayCardName(card));
  });
  readonly manaSourceTotal = computed(() => this.manaSourceProfiles().reduce((sum, profile) => sum + profile.sourceCount, 0));
  readonly manaSourceCardCount = computed(() => (this.deck()?.cards ?? [])
    .filter((entry) => entry.section === 'main' && this.isManaSourceCard(entry))
    .reduce((sum, entry) => sum + entry.quantity, 0));
  readonly manaSourceDonutBackground = computed(() => this.buildManaSourceDonutBackground());
  readonly deckColorIdentitySymbols = computed(() => this.commanderColorIdentitySymbols());
  readonly deckbuilderSearchFilters = computed<CardSearchFilters>(() => {
    const commanderIdentity = this.commanderColorIdentity();
    return commanderIdentity.length > 0 ? { colorIdentity: commanderIdentity } : {};
  });
  readonly missingItems = computed(() => this.buildMissingItems());
  readonly cardGroups = computed(() => this.buildCardGroups());
  readonly playableSectionCount = computed(() => this.cardGroups()
    .filter((group) => !NON_PLAYABLE_CARD_GROUP_IDS.has(group.id))
    .length);
  readonly cardColumns = computed(() => this.buildCardColumns());
  readonly visiblePrintVersionOptions = computed(() => this.printVersionCardsForSelectedLanguage());
  readonly hasSinglePrintVersionOption = computed(() => (
    !this.loadingPrintVersions() && this.visiblePrintVersionOptions().length === 1
  ));
  readonly printVersionGroups = computed(() => this.buildPrintVersionGroups());

  deckName = '';
  decklist = '';
  missingSearchQuery = '';
  private previewEnterTimeout: ReturnType<typeof setTimeout> | null = null;
  private lastPreviewPointer: PointerPosition | null = null;
  private lastPreviewAnchor: HTMLElement | null = null;
  private bracketRequestId = 0;
  private importFileReader: FileReader | null = null;

  constructor() {
    void this.load();
  }

  setViewMode(mode: DeckEditorViewMode): void {
    this.viewModePreference.remember(mode);
    this.closeTransientOverlays();
    this.hideHoverList();
  }

  destroy(): void {
    this.cancelImportFileRead();
    this.cancelScheduledValidation();
    this.validationRequest++;
    this.hideHoverList();
    if (this.previewEnterTimeout) {
      clearTimeout(this.previewEnterTimeout);
    }
    this.imageCache.clear();
  }

  closeCardMenu(): void {
    this.cardMenu.set(null);
  }

  closeTransientOverlays(): void {
    this.closeCardMenu();
    this.hideCardPreview();
    if (!this.hoverList()?.pinnedBy) {
      this.hideHoverList();
    }
  }

  closePrintVersionModal(): void {
    this.printVersionModalOpen.set(false);
    this.printVersionEntry.set(null);
    this.printVersionInitialCard.set(null);
    this.selectedPrintVersion.set(null);
    this.printVersionOptions.set([]);
    this.loadingPrintVersions.set(false);
    this.printVersionSelectionError.set(null);
  }

  async load(): Promise<void> {
    const identifier = this.route.snapshot.paramMap.get('slug') ?? this.route.snapshot.paramMap.get('id');
    if (!identifier) {
      this.error.set('errors.runtime.missing-deck-slug');
      this.loading.set(false);
      return;
    }

    this.loading.set(true);
    this.loadingStore.startBlocking();
    let blocking = true;
    const releaseBlocking = () => {
      if (blocking) {
        blocking = false;
        this.loadingStore.stopBlocking();
      }
    };
    const unregisterDestroy = this.destroyRef.onDestroy(releaseBlocking);

    try {
      const response = await firstValueFrom(this.loadDeckForRouteIdentifier(identifier));
      this.validation.set(null);
      this.validationStatus.set('idle');
      this.deck.set(response.deck);
      this.deckName = response.deck.name;
      this.tokens.set([]);
      this.unresolvedTokens.set([]);
      this.missing.set([]);
      this.missingSourceEntries.set([]);
      this.drawOpeningHand(response.deck);
      this.refreshHistory(response.deck.id);
      await Promise.all([
        this.refreshTokens(response.deck.id),
        this.refreshBackendValidation(response.deck.id),
        this.refreshBracket(response.deck.id),
        this.preloadInitialCommanderImages(response.deck),
      ]);
      await this.redirectLegacyDeckId(identifier, response.deck);
    } catch (error) {
      if (error instanceof HttpErrorResponse && error.status === 404) {
        this.notFoundNavigation.markUrlAsNotFound(this.router.url);
        await this.router.navigateByUrl('/404', { replaceUrl: true });
        return;
      }

      this.error.set(this.apiErrorMessage(error, 'Could not load deck.'));
    } finally {
      this.loading.set(false);
      unregisterDestroy();
      releaseBlocking();
    }
  }

  private loadDeckForRouteIdentifier(identifier: string) {
    return this.isUuidIdentifier(identifier)
      ? this.decksApi.get(identifier)
      : this.decksApi.getBySlug(identifier);
  }

  private async redirectLegacyDeckId(identifier: string, deck: Deck): Promise<void> {
    if (!this.isUuidIdentifier(identifier)) {
      return;
    }

    const routeIdentifier = deckEditorIdentifier(deck);
    if (routeIdentifier === identifier) {
      return;
    }

    await this.router.navigate(['/decks', routeIdentifier], { replaceUrl: true });
  }

  private isUuidIdentifier(identifier: string): boolean {
    return UUID_IDENTIFIER_PATTERN.test(identifier);
  }

  async rename(id: string): Promise<void> {
    if (this.contentSafety.hasProhibitedContent(this.deckName)) {
      this.contentSafety.showProhibitedContentModal();
      return;
    }

    try {
      const response = await firstValueFrom(this.decksApi.rename(id, this.deckName.trim()));
      this.deck.set(response.deck);
      this.deckName = response.deck.name;
      this.recordHistory(response.deck, 'Rename');
    } catch (error) {
      this.error.set(this.apiErrorMessage(error, 'Could not rename deck.'));
    }
  }

  async updateDeckName(id: string, value: string): Promise<boolean> {
    const name = value.trim();
    this.metadataActionError.set(null);
    if (this.deckMetadataUpdating() || !name || name.length > this.maxDeckNameLength) {
      return false;
    }

    if (this.contentSafety.hasProhibitedContent(name)) {
      this.contentSafety.showProhibitedContentModal();
      return false;
    }

    return this.updateDeckMetadata(id, { name }, 'Rename');
  }

  async toggleDeckVisibility(id: string): Promise<boolean> {
    this.metadataActionError.set(null);
    if (this.deckMetadataUpdating()) {
      return false;
    }

    const deck = this.deck();
    if (!deck || deck.id !== id) {
      return false;
    }

    const visibility: DeckVisibility = (deck.visibility ?? 'private') === 'public' ? 'private' : 'public';
    return this.updateDeckMetadata(id, { visibility }, `Set visibility to ${visibility}`);
  }

  async updateDeckCosmetics(id: string, cosmetics: DeckCosmeticsUpdate): Promise<boolean> {
    this.metadataActionError.set(null);
    if (this.deckMetadataUpdating() || (!cosmetics.backgroundName && !cosmetics.sleevesName)) {
      return false;
    }

    this.deckCosmeticsUpdating.set(true);
    try {
      return await this.updateDeckMetadata(id, cosmetics, 'Update deck cosmetics');
    } finally {
      this.deckCosmeticsUpdating.set(false);
    }
  }

  private async updateDeckMetadata(
    id: string,
    payload: {
      readonly name?: string;
      readonly visibility?: DeckVisibility;
      readonly backgroundName?: string;
      readonly sleevesName?: string;
    },
    historySource: string,
  ): Promise<boolean> {
    const currentDeck = this.deck();
    if (!currentDeck || currentDeck.id !== id || this.deckMetadataUpdating()) {
      return false;
    }

    this.deckMetadataUpdating.set(true);
    try {
      const response = await firstValueFrom(this.decksApi.update(id, payload));
      const responseDeck = response.deck;
      const updatedDeck: Deck = {
        ...responseDeck,
        cards: Array.isArray(responseDeck.cards) && responseDeck.cards.length > 0
          ? this.deckCardsOf(responseDeck)
          : this.deckCardsOf(currentDeck),
      };

      this.deck.set(updatedDeck);
      if (payload.name !== undefined) {
        this.deckName = updatedDeck.name;
      }
      this.recordHistory(updatedDeck, historySource);
      return true;
    } catch (error) {
      this.metadataActionError.set(this.apiErrorMessage(error, 'Could not update deck.'));
      return false;
    } finally {
      this.deckMetadataUpdating.set(false);
    }
  }

  async importDeck(id: string): Promise<void> {
    if (!this.decklist.trim() || this.importFileLoading() || this.importSubmitting()) {
      return;
    }

    const decklist = this.decklist;
    this.importSubmitting.set(true);
    this.closeImportModal();
    this.loadingStore.startBlocking();
    let blocking = true;
    const releaseBlocking = () => {
      if (blocking) {
        blocking = false;
        this.loadingStore.stopBlocking();
      }
    };
    const unregisterDestroy = this.destroyRef.onDestroy(releaseBlocking);
    try {
      const previousDeck = this.deck();
      const response = await firstValueFrom(this.decksApi.importDecklist(id, decklist));
      this.deck.set(response.deck);
      this.missing.set(response.missing);
      this.missingSourceEntries.set(response.missingCards ?? []);
      this.drawOpeningHand(response.deck);
      this.importResult.set({
        kind: 'success',
        stats: {
          parsedCards: response.summary?.parsedCards ?? 0,
          importedCards: response.summary?.importedCards ?? (response.deck.cards ?? []).reduce((total, entry) => total + entry.quantity, 0),
          missingCards: response.missing.length,
        },
        missing: response.missing,
      });
      this.missingSearch.set(null);
      this.recordHistory(response.deck, 'Import decklist');
      this.refreshTokensIfPlayableCardsChanged(previousDeck, response.deck);
      this.scheduleBackendValidation(response.deck.id);
      void this.refreshBracket(response.deck.id);
    } catch (error) {
      this.importResult.set({ kind: 'error', message: this.apiErrorMessage(error, 'deckBuilder.deckEditor.importFailed') });
    } finally {
      unregisterDestroy();
      releaseBlocking();
      this.importSubmitting.set(false);
    }
  }

  async validate(id: string): Promise<void> {
    await this.refreshBackendValidation(id);
  }

  loadDeckFile(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) {
      return;
    }

    this.cancelImportFileRead();
    this.importFileError.set(null);
    this.importFileLoading.set(true);
    const reader = new FileReader();
    this.importFileReader = reader;
    input.value = '';
    reader.onload = () => {
      this.zone.run(() => {
        if (this.importFileReader !== reader) return;
        this.decklist = String(reader.result ?? '');
        this.importFileReader = null;
        this.importFileLoading.set(false);
      });
    };
    reader.onerror = () => this.zone.run(() => {
      if (this.importFileReader !== reader) return;
      this.importFileReader = null;
      this.importFileLoading.set(false);
      this.importFileError.set('deckBuilder.deckEditor.importFileReadError');
    });
    reader.readAsText(file);
  }

  openImportModal(): void {
    this.resetImportDraft();
    this.importResult.set(null);
    this.importModalOpen.set(true);
  }

  closeImportModal(): void {
    this.importModalOpen.set(false);
    this.resetImportDraft();
  }

  closeImportResult(): void {
    this.importResult.set(null);
  }

  private resetImportDraft(): void {
    this.cancelImportFileRead();
    this.decklist = '';
    this.importFileError.set(null);
    this.importFileLoading.set(false);
  }

  private cancelImportFileRead(): void {
    const reader = this.importFileReader;
    this.importFileReader = null;
    if (reader && reader.readyState === FileReader.LOADING) reader.abort();
  }

  exportDeck(deck: Deck): void {
    this.importExport.downloadDeck(deck);
  }

  toggleGroup(groupId: string): void {
    const next = new Set(this.collapsedGroups());
    if (next.has(groupId)) {
      next.delete(groupId);
    } else {
      next.add(groupId);
    }
    this.collapsedGroups.set(next);
  }

  isGroupCollapsed(groupId: string): boolean {
    return this.collapsedGroups().has(groupId);
  }

  curveSegmentHeight(count: number): number {
    const max = Math.max(...this.analysis().manaCurve.map((bucket) => bucket.total), 1);
    return Math.max((count / max) * 100, count > 0 ? 12 : 0);
  }

  curveSpellShare(spells: number, total: number): string {
    return `${total > 0 ? Math.round((spells / total) * 100) : 0}%`;
  }

  curveHoverItems(manaValue: number, kind: 'permanent' | 'spell'): string[] {
    const entries = (this.deck()?.cards ?? [])
      .filter((entry) => entry.section === 'main')
      .filter((entry) => Math.min(this.cardManaValue(entry.card), 9) === manaValue)
      .filter((entry) => kind === 'spell' ? this.isSpellEntry(entry) : !this.isSpellEntry(entry))
      .map((entry) => entry.card.name);

    return Array.from(new Set(entries)).sort((left, right) => left.localeCompare(right));
  }

  showCurveHoverList(event: Pick<MouseEvent, 'clientX' | 'clientY'>, manaValue: number): void {
    this.cancelHideHoverList();
    this.hoverList.set({
      title: this.translateText('deckBuilder.deckManaCurvePanel.manaValue', { value: this.curveManaValueLabel(manaValue) }),
      items: [],
      sections: [
        {
          title: this.translateText('deckBuilder.deckManaCurvePanel.permanents'),
          items: this.curveHoverItems(manaValue, 'permanent'),
        },
        {
          title: this.translateText('deckBuilder.deckManaCurvePanel.spells'),
          items: this.curveHoverItems(manaValue, 'spell'),
        },
      ],
      pointerY: event.clientY,
      pointerX: event.clientX,
    });
  }

  copyMissing(name: string): void {
    void navigator.clipboard?.writeText(name);
  }

  curveManaValueLabel(manaValue: number): string {
    return manaValue === 9 ? '9+' : `${manaValue}`;
  }

  drawOpeningHand(deck = this.deck()): void {
    const entries = this.deckCardsOf(deck)
      .filter((entry) => entry.section === 'main')
      .flatMap((entry) => Array.from({ length: entry.quantity }, (_, index) => ({
        id: `${entry.id}-${index}`,
        card: entry.card,
        name: entry.card.name,
        typeLine: entry.card.typeLine,
        manaCost: entry.card.manaCost,
        imageUrl: this.imageUrl(entry.card),
      })));

    const hand = shuffleItems(entries).slice(0, 7);
    for (const item of hand) {
      this.ensureCardImage(item.card);
    }
    this.openingHand.set(hand);
  }

  async searchMissing(name: string): Promise<void> {
    this.missingAddTarget.set(name);
    this.missingSearchQuery = name;
    await this.searchMissingQuery();
  }

  async searchMissingQuery(): Promise<void> {
    const query = this.missingSearchQuery.trim();
    if (!query) {
      return;
    }

    try {
      const response = await firstValueFrom(this.cardsApi.search(query, 1, MISSING_CARD_SEARCH_LIMIT));
      this.missingSearch.set({ name: query, cards: response.data });
    } catch {
      this.missingSearch.set({ name: query, cards: [] });
    }
  }

  saveMissing(name: string, deckId: string): void {
    this.missingStore.add(name, deckId);
  }

  async addMissingCard(missingName: string, card: Card): Promise<void> {
    const currentDeck = this.deck();
    if (!currentDeck) {
      return;
    }

    const targetName = this.missingAddTarget() ?? missingName;
    const sourceEntries = this.missingSourceEntries().filter((entry) => entry.name.toLowerCase() === targetName.toLowerCase());
    const quantity = sourceEntries.reduce((total, entry) => total + entry.quantity, 0) || 1;
    const section = (sourceEntries.find((entry) => entry.section === 'commander')?.section
      ?? sourceEntries.find((entry) => entry.section === 'sideboard')?.section
      ?? sourceEntries.find((entry) => entry.section === 'maybeboard')?.section
      ?? sourceEntries[0]?.section
      ?? 'main') as DeckSection;

    try {
      const response = await firstValueFrom(this.decksApi.addCard(currentDeck.id, {
        scryfallId: card.scryfallId,
        quantity,
        section,
      }));
      this.deck.set(response.deck);
      this.missing.set(this.missing().filter((name) => name !== targetName));
      this.missingSourceEntries.set(this.missingSourceEntries().filter((entry) => entry.name.toLowerCase() !== targetName.toLowerCase()));
      this.recordHistory(response.deck, `Manual add ${card.name}`);
      this.refreshTokensIfPlayableCardsChanged(currentDeck, response.deck);
      this.scheduleBackendValidation(response.deck.id);
      void this.refreshBracket(response.deck.id);
    } catch (error) {
      this.error.set(this.apiErrorMessage(error, 'Could not add selected card.'));
    }
  }

  addSearchedCard(card: Card, amount: number): void {
    void this.addSearchedCardInternal(card, amount);
  }

  missingPreview(): string {
    const items = this.missingItems();
    const preview = items.slice(0, 6).map((item) => `${item.quantity} ${item.name}`).join(', ');
    return items.length > 6 ? `${preview}...` : preview;
  }

  ignoreMissing(name: string): void {
    this.missingStore.ignoreForSession(name);
    this.missing.set([...this.missing()]);
  }

  recordHistory(deck: Deck, source: string): void {
    this.historyStore.record(deck, source);
    this.refreshHistory(deck.id);
  }

  restoreHistory(entry: DeckHistoryEntry): void {
    this.restoreTarget.set(entry);
    this.restoreModalOpen.set(true);
  }

  async confirmRestoreHistory(deckId: string): Promise<void> {
    const entry = this.restoreTarget();
    const current = this.deck();
    if (!current || !entry) {
      return;
    }

    try {
      this.historyStore.record(current, 'Before restore');
      const response = await firstValueFrom(this.decksApi.importDecklist(deckId, entry.decklist));
      this.deck.set(response.deck);
      this.deckName = response.deck.name;
      this.missing.set(response.missing);
      this.missingSourceEntries.set(response.missingCards ?? []);
      this.missingSearch.set(null);
      this.refreshHistory(deckId);
      this.refreshTokensIfPlayableCardsChanged(current, response.deck);
      this.scheduleBackendValidation(deckId);
      void this.refreshBracket(deckId);
      this.restoreModalOpen.set(false);
      this.restoreTarget.set(null);
    } catch (error) {
      this.error.set(this.apiErrorMessage(error, 'Could not restore history entry.'));
    }
  }

  confirmClearHistory(deckId: string): void {
    this.historyStore.clear(deckId);
    this.refreshHistory(deckId);
    this.clearHistoryModalOpen.set(false);
  }

  formatDate(value: string): string {
    return new Intl.DateTimeFormat('en', {
      month: 'short',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
    }).format(new Date(value));
  }

  isCardInvalidForDeck(card: Card): boolean {
    const format = this.deckFormatKey();
    const legality = (card.legalities?.[format] ?? '').toLowerCase();
    if (format === 'commander') {
      return !card.commanderLegal || ['banned', 'not_legal'].includes(legality);
    }

    return ['banned', 'not_legal'].includes(legality) || legality === '';
  }

  invalidCardMessage(_card: Card): string {
    return this.translateText('deckBuilder.deckEditor.validationReport.illegalCard');
  }

  toggleCardMenu(event: MouseEvent, entry: DeckCard): void {
    event.stopPropagation();
    this.hideCardPreview();
    const current = this.cardMenu();
    if (current?.entryId === entry.id) {
      this.cardMenu.set(null);
      return;
    }
    if (current) {
      this.cardMenu.set(null);
      return;
    }

    const position = this.cardMenuPosition(event);
    this.ensureCardImage(entry.card);
    this.cardMenu.set({
      entryId: entry.id,
      top: position.top,
      left: position.left,
      amount: 1,
      showImagePreview: this.shouldShowCardMenuImagePreview(),
    });
  }

  setCardMenuAmount(value: unknown): void {
    const current = this.cardMenu();
    if (!current) {
      return;
    }

    this.cardMenu.set({
      ...current,
      amount: this.normalizeQuantity(value),
    });
  }

  async addCardCopy(event: MouseEvent, entry: DeckCard): Promise<void> {
    event.stopPropagation();
    const currentDeck = this.deck();
    if (!currentDeck) {
      return;
    }

    try {
      const response = entry.section === 'commander'
        ? await this.addCopiesToMain(currentDeck, entry.card, this.cardMenuAmount())
        : await firstValueFrom(this.decksApi.updateCard(currentDeck.id, entry.id, {
          quantity: entry.quantity + this.cardMenuAmount(),
        }));
      this.applyDeckUpdate(response.deck, `Add copy ${entry.card.name}`);
    } catch (error) {
      this.error.set(this.apiErrorMessage(error, 'Could not add card copy.'));
    }
  }

  async removeCardCopy(event: MouseEvent, entry: DeckCard): Promise<void> {
    event.stopPropagation();
    const currentDeck = this.deck();
    if (!currentDeck) {
      return;
    }

    try {
      const response = this.cardMenuAmount() >= entry.quantity
        ? await firstValueFrom(this.decksApi.removeCard(currentDeck.id, entry.id))
        : await firstValueFrom(this.decksApi.updateCard(currentDeck.id, entry.id, {
          quantity: entry.quantity - this.cardMenuAmount(),
        }));
      this.applyDeckUpdate(response.deck, `Remove copy ${entry.card.name}`);
    } catch (error) {
      this.error.set(this.apiErrorMessage(error, 'Could not remove card copy.'));
    }
  }

  async moveCardToSection(event: MouseEvent, entry: DeckCard, target: DeckSection): Promise<void> {
    event.stopPropagation();
    const currentDeck = this.deck();
    if (!currentDeck || entry.section === target) {
      this.cardMenu.set(null);
      return;
    }

    try {
      let deck: Deck;
      if (target === 'commander') {
        deck = await this.moveCardIntoCommander(currentDeck, entry);
      } else if (entry.section === 'commander') {
        deck = await this.moveCommanderOut(currentDeck, entry, target);
      } else {
        const response = await firstValueFrom(this.decksApi.updateCard(currentDeck.id, entry.id, { section: target }));
        deck = response.deck;
      }

      this.applyDeckUpdate(deck, `Move ${entry.card.name} to ${this.sectionLabel(target)}`);
    } catch (error) {
      this.error.set(this.apiErrorMessage(error, `Could not move card to ${this.sectionLabel(target)}.`));
    }
  }

  openPrintVersionModal(event: MouseEvent, entry: DeckCard): void {
    event.stopPropagation();
    this.cardMenu.set(null);
    this.printVersionEntry.set(entry);
    this.printVersionInitialCard.set(entry.card);
    this.selectedPrintVersion.set(null);
    this.printVersionOptions.set([]);
    this.printVersionSelectionError.set(null);
    this.printVersionModalOpen.set(true);
    void this.loadPrintVersions(entry);
  }

  openCardDetails(event: MouseEvent, entry: DeckCard): void {
    event.stopPropagation();
    this.closeCardMenu();
    this.detailsCard.set(entry.card);
  }

  closeCardDetails(): void {
    this.detailsCard.set(null);
  }

  selectPrintVersion(card: Card): void {
    if (this.savingPrintVersionId()) return;

    this.printVersionSelectionError.set(null);
    this.selectedPrintVersion.set(this.isCurrentPrintVersion(card) ? null : card);
  }

  isSelectedPrintVersion(card: Card): boolean {
    const selected = this.selectedPrintVersion() ?? this.printVersionEntry()?.card;
    return selected?.scryfallId === card.scryfallId;
  }

  async savePrintVersion(): Promise<void> {
    const currentDeck = this.deck();
    const entry = this.printVersionEntry();
    const card = this.selectedPrintVersion();
    if (!currentDeck || !entry || !card || !this.canSavePrintVersion()) {
      return;
    }

    this.savingPrintVersionId.set(card.scryfallId);
    this.printVersionSelectionError.set(null);
    try {
      const response = await firstValueFrom(this.decksApi.selectPrinting(currentDeck.id, entry.id, card.scryfallId));
      this.applyDeckUpdate(response.deck, `Change print version ${entry.card.name}`, {
        refreshValidation: false,
      });
      if (response.deck.cards && !response.deck.cards.some((candidate) => candidate.id === entry.id)) {
        this.scheduleBackendValidation(currentDeck.id);
      }
      if (this.printVersionEntry()?.id === entry.id) {
        // The API can merge this entry into an existing printing in the same section.
        const updatedEntry = response.deck.cards?.find((candidate) =>
          candidate.section === entry.section && candidate.card.scryfallId === card.scryfallId
        );
        this.printVersionEntry.set(updatedEntry ?? { ...entry, card });
        this.selectedPrintVersion.set(null);
      }
    } catch (error) {
      if (this.printVersionEntry()?.id === entry.id) {
        this.printVersionSelectionError.set(this.apiErrorMessage(error, 'Could not select print version.'));
      }
    } finally {
      this.savingPrintVersionId.set(null);
    }
  }

  isCurrentPrintVersion(card: Card): boolean {
    return this.printVersionEntry()?.card.scryfallId === card.scryfallId;
  }

  printVersionMeta(card: Card): string {
    const setCode = card.set?.toUpperCase();
    const collectorNumber = card.collectorNumber;
    return [setCode, collectorNumber].filter(Boolean).join(' #') || 'Unknown printing';
  }

  private buildPrintVersionGroups(): PrintVersionGroup[] {
    const cards = this.visiblePrintVersionOptions();
    if (cards.length === 0) {
      return [];
    }

    const groups = new Map<SupportedCardLanguageCode, Card[]>();
    for (const card of cards) {
      const language = this.printVersionLanguage(card) ?? 'en';
      const group = groups.get(language) ?? [];
      group.push(card);
      groups.set(language, group);
    }

    return Array.from(groups, ([language, groupCards]) => ({
      title: this.localizedLanguageName(language),
      cards: groupCards,
    }));
  }

  showHoverList(event: Pick<MouseEvent, 'clientX' | 'clientY'>, title: string, items: readonly string[], manaSymbol?: string): void {
    this.cancelHideHoverList();
    this.hoverList.set({
      title,
      items: [...items],
      manaSymbol,
      pointerY: event.clientY,
      pointerX: event.clientX,
    });
  }

  moveHoverList(event: MouseEvent): void {
    const current = this.hoverList();
    if (!current || current.pinnedBy) {
      return;
    }

    this.hoverList.set({
      ...current,
      pointerY: event.clientY,
      pointerX: event.clientX,
    });
  }

  hideHoverList(): void {
    this.cancelHideHoverList();
    this.hoverList.set(null);
  }

  scheduleHideHoverList(): void {
    if (this.hoverList()?.pinnedBy) return;
    this.hoverDismiss.schedule(() => this.hideHoverList());
  }

  pinHoverList(owner: symbol): void {
    this.cancelHideHoverList();
    const current = this.hoverList();
    if (current) this.hoverList.set({ ...current, pinnedBy: owner });
  }

  cancelHideHoverList(): void {
    this.hoverDismiss.cancel();
  }

  shouldShowManaCost(card: Card): boolean {
    const manaCost = this.displayCardManaCost(card);
    if (manaCost) {
      return true;
    }

    return !normalizedCardTypeLine(card, this.displayCardFace(card)).includes('land');
  }

  imageUrl(card: Card): string | null {
    return this.imageCache.imageUrl(card);
  }

  displayCardImageUrl(card: Card): string | null {
    return bestCardFaceImage(this.displayCardFace(card)) ?? this.imageUrl(card);
  }

  ensureCardImage(card: Card): void {
    this.imageCache.load(card);
  }

  ensureCardImages(cards: readonly DeckCard[]): void {
    for (const entry of cards) {
      this.ensureCardImage(entry.card);
    }
  }

  showCardPreview(event: MouseEvent, card: Card, anchorElement?: HTMLElement): void {
    if (this.cardMenu()) {
      return;
    }

    if (this.previewEnterTimeout) {
      clearTimeout(this.previewEnterTimeout);
    }

    this.lastPreviewPointer = { x: event.clientX, y: event.clientY };
    this.lastPreviewAnchor = anchorElement ?? null;
    this.previewEnterTimeout = setTimeout(() => {
      if (this.cardMenu()) {
        return;
      }

      this.updateActivePreviewPosition(card, this.displayCardImageUrl(card));
      void this.resolvePreviewImage(card);
      this.previewEnterTimeout = null;
    }, 180);
  }

  moveCardPreview(event: MouseEvent): void {
    if (this.cardMenu()) {
      this.hideCardPreview();
      return;
    }

    const preview = this.cardPreview();
    if (!preview) {
      return;
    }

    if (this.lastPreviewAnchor) {
      this.updateActivePreviewPosition(preview.card, preview.imageUrl);
      return;
    }

    this.lastPreviewPointer = { x: event.clientX, y: event.clientY };
    this.updatePreviewPosition(this.lastPreviewPointer, preview.card, preview.imageUrl);
  }

  hideCardPreview(): void {
    if (this.previewEnterTimeout) {
      clearTimeout(this.previewEnterTimeout);
      this.previewEnterTimeout = null;
    }
    this.lastPreviewPointer = null;
    this.lastPreviewAnchor = null;
    this.cardPreview.set(null);
  }

  hasAlternateFace(card: Card): boolean {
    return hasAlternateCardFace(card);
  }

  displayCardName(card: Card): string {
    if (this.hasAlternateFace(card)) {
      return card.name;
    }

    return this.displayCardFace(card)?.name ?? card.name;
  }

  displayCardListName(card: Card): string {
    return card.name;
  }

  displayCardTypeLine(card: Card): string | null {
    const typeLine = resolveCardTypeLine(card, this.displayCardFace(card));

    return typeLine ? primaryTypeLinePart(typeLine) : null;
  }

  displayCardManaCost(card: Card): string | null {
    const face = this.displayCardFace(card);

    return face?.manaCost ?? card.manaCost;
  }

  toggleCardFace(event: MouseEvent, card: Card, options: ToggleCardFaceOptions = {}): void {
    event.preventDefault();
    event.stopPropagation();
    event.stopImmediatePropagation();
    if (this.previewEnterTimeout) {
      clearTimeout(this.previewEnterTimeout);
      this.previewEnterTimeout = null;
    }

    const next = { ...this.flippedFaces() };
    next[card.scryfallId] = !next[card.scryfallId];
    this.flippedFaces.set(next);

    if (options.updatePreview ?? true) {
      this.lastPreviewPointer = { x: event.clientX, y: event.clientY };
      this.updateActivePreviewPosition(card, this.displayCardImageUrl(card));
      void this.resolvePreviewImage(card);
    }
  }

  resetCardFace(card: Card): boolean {
    if (!this.isFaceFlipped(card)) {
      return false;
    }

    const next = { ...this.flippedFaces() };
    delete next[card.scryfallId];
    this.flippedFaces.set(next);

    return true;
  }

  private async addSearchedCardInternal(card: Card, amount: number): Promise<void> {
    const currentDeck = this.deck();
    if (!currentDeck) {
      return;
    }

    try {
      const response = await this.addCopiesToMain(currentDeck, card, amount);
      this.applyDeckUpdate(response.deck, `Manual add ${card.name}`);
    } catch (error) {
      this.error.set(this.apiErrorMessage(error, 'Could not add selected card.'));
    }
  }

  private refreshHistory(deckId: string): void {
    this.history.set(this.historyStore.list(deckId));
  }

  private buildMissingItems(): MissingCardItem[] {
    const aggregated = new Map<string, MissingCardItem>();
    for (const source of this.missingSourceEntries()) {
      if (this.missingStore.isIgnored(source.name)) {
        continue;
      }

      const key = source.name.toLowerCase();
      const existing = aggregated.get(key);
      if (existing) {
        existing.quantity += source.quantity;
        if (source.section === 'commander' || source.section === 'sideboard' || source.section === 'maybeboard') {
          existing.section = source.section as DeckSection;
        }
        continue;
      }

      aggregated.set(key, {
        name: source.name,
        quantity: source.quantity,
        section: this.normalizeMissingSection(source.section),
        watched: this.missingStore.isWatched(source.name),
      });
    }

    if (aggregated.size > 0) {
      return Array.from(aggregated.values()).filter((item) => this.missing().includes(item.name));
    }

    return this.missing()
      .filter((name) => !this.missingStore.isIgnored(name))
      .map((name) => ({
        name,
        quantity: 1,
        section: 'main' as DeckSection,
        watched: this.missingStore.isWatched(name),
      }));
  }

  private buildCardGroups(): DeckCardGroup[] {
    const cards = [...(this.deck()?.cards ?? [])];
    const groups: DeckCardGroup[] = [];
    const assigned = new Set<string>();
    const assignedMdfcLandQuantity = () => cards
      .filter((entry) => assigned.has(entry.id) && this.isMdfcLandEntry(entry))
      .reduce((total, entry) => total + entry.quantity, 0);

    for (const group of GROUPS) {
      const items = cards.filter((entry) => !assigned.has(entry.id) && group.matcher(entry));
      const groupCards = sortCardsWithinSection(items);
      if (items.length === 0 && group.id !== 'commander') {
        continue;
      }

      const mdfcLandQuantity = group.id === 'land' ? assignedMdfcLandQuantity() : 0;
      items.forEach((entry) => assigned.add(entry.id));
      groups.push(this.toCardGroup(group.id, group.title, groupCards, mdfcLandQuantity));
    }

    const remaining = cards.filter((entry) => (
      !assigned.has(entry.id)
      && entry.section !== 'sideboard'
      && entry.section !== 'maybeboard'
    ));
    if (remaining.length > 0) {
      groups.push(this.toCardGroup('other', 'community.deckViewer.groups.other', sortCardsWithinSection(remaining)));
    }

    const sideboard = cards.filter((entry) => !assigned.has(entry.id) && entry.section === 'sideboard');
    if (sideboard.length > 0) {
      sideboard.forEach((entry) => assigned.add(entry.id));
      groups.push(this.toCardGroup('sideboard', 'shared.text.sideboard', sortSideboardCards(sideboard)));
    }

    const considering = cards.filter((entry) => !assigned.has(entry.id) && entry.section === 'maybeboard');
    if (considering.length > 0) {
      considering.forEach((entry) => assigned.add(entry.id));
      groups.push(this.toCardGroup('considering', 'shared.text.considering', sortCardsWithinSection(considering)));
    }

    const tokens = this.tokens();
    const unresolvedTokens = this.unresolvedTokens();
    if (tokens.length > 0 || unresolvedTokens.length > 0) {
      groups.push({
        id: 'tokens',
        title: this.translateText('deckBuilder.deckEditor.derivedTokens'),
        cards: [],
        quantity: tokens.length,
        tokens,
        unresolvedTokens,
      });
    }

    return groups;
  }

  private toCardGroup(id: string, titleKey: string, cards: DeckCard[], mdfcLandQuantity = 0): DeckCardGroup {
    const quantity = cards.reduce((total, entry) => total + entry.quantity, 0);
    const includingMdfc = quantity + mdfcLandQuantity;

    return {
      id,
      title: this.translateText(titleKey),
      cards,
      quantity,
      ...(id === 'land' && mdfcLandQuantity > 0
        ? { detail: this.translateText('community.deckViewer.groups.includingMdfc', { count: includingMdfc }) }
        : {}),
    };
  }

  private translateText(key: string, params?: Record<string, unknown>): string {
    const translated = this.translate?.instant(key, params);

    return typeof translated === 'string' && translated !== key
      ? translated
      : runtimeTranslationFallback(key, params);
  }

  private buildCardColumns(): DeckCardColumn[] {
    const groups = this.cardGroups();
    if (groups.length === 0) {
      return [];
    }

    const totalWeight = groups.reduce((total, group) => total + deckCardGroupColumnWeight(group), 0);
    const columnCount = Math.min(
      DECK_TEXT_VIEW_MAX_COLUMNS,
      Math.max(1, Math.ceil(totalWeight / DECK_TEXT_VIEW_TARGET_COLUMN_WEIGHT)),
      groups.length,
    );

    return balanceDeckCardColumns(groups, columnCount);
  }

  private cardManaValue(card: Card): number {
    const cost = card.manaCost;
    if (!cost) {
      return 0;
    }

    return (cost.match(/\{[^}]+\}/g) ?? []).reduce((total, symbol) => {
      const value = symbol.slice(1, -1);
      const numeric = Number.parseInt(value, 10);

      if (Number.isFinite(numeric)) {
        return total + numeric;
      }

      return value === 'X' ? total : total + 1;
    }, 0);
  }

  private applyDeckUpdate(
    deck: Deck,
    historySource: string,
    options: { refreshValidation?: boolean } = {},
  ): void {
    const previousDeck = this.deck();
    const responseIncludesCards = Array.isArray(deck.cards);
    const normalizedDeck = {
      ...deck,
      cards: responseIncludesCards ? this.deckCardsOf(deck) : this.deckCardsOf(this.deck()),
    };
    this.deck.set(normalizedDeck);
    this.drawOpeningHand(normalizedDeck);
    this.cardMenu.set(null);
    this.refreshTokensIfPlayableCardsChanged(previousDeck, normalizedDeck);
    if (options.refreshValidation ?? true) {
      this.scheduleBackendValidation(deck.id);
      void this.refreshBracket(deck.id);
    }
    if (responseIncludesCards) {
      this.recordHistory(normalizedDeck, historySource);
    } else {
      void this.reloadDeckCards(deck.id, historySource);
    }
  }

  private async moveCardIntoCommander(currentDeck: Deck, entry: DeckCard): Promise<Deck> {
    if (entry.section === 'commander') {
      return currentDeck;
    }

    const currentCommanders = (currentDeck.cards ?? []).filter((candidate) => candidate.section === 'commander');
    if (currentCommanders.length >= 2) {
      throw new Error('Commander slot already has two cards.');
    }

    let response = await firstValueFrom(this.decksApi.replaceCommanders(currentDeck.id, [
      ...currentCommanders.map((candidate) => ({ scryfallId: candidate.card.scryfallId })),
      { scryfallId: entry.card.scryfallId },
    ]));
    let nextDeck = await this.ensureDeckCardsLoaded(response.deck);

    if (entry.section !== 'main') {
      const sourceEntry = this.deckCardsOf(nextDeck).find((candidate) => (
        candidate.section === entry.section
        && candidate.card.scryfallId === entry.card.scryfallId
      ));
      if (sourceEntry) {
        response = sourceEntry.quantity > 1
          ? await firstValueFrom(this.decksApi.updateCard(nextDeck.id, sourceEntry.id, { quantity: sourceEntry.quantity - 1 }))
          : await firstValueFrom(this.decksApi.removeCard(nextDeck.id, sourceEntry.id));
        nextDeck = await this.ensureDeckCardsLoaded(response.deck);
      }
    }

    return nextDeck;
  }

  private async moveCommanderOut(currentDeck: Deck, entry: DeckCard, target: Exclude<DeckSection, 'commander'>): Promise<Deck> {
    const remainingCommanders = (currentDeck.cards ?? [])
      .filter((candidate) => candidate.section === 'commander' && candidate.id !== entry.id)
      .map((candidate) => ({ scryfallId: candidate.card.scryfallId }));

    let response = await firstValueFrom(this.decksApi.replaceCommanders(currentDeck.id, remainingCommanders));
    let nextDeck = await this.ensureDeckCardsLoaded(response.deck);
    if (target === 'main') {
      return nextDeck;
    }

    const mainEntry = this.deckCardsOf(nextDeck).find((candidate) => (
      candidate.section === 'main'
      && candidate.card.scryfallId === entry.card.scryfallId
    ));
    if (!mainEntry) {
      return nextDeck;
    }

    if (mainEntry.quantity > 1) {
      response = await firstValueFrom(this.decksApi.updateCard(nextDeck.id, mainEntry.id, { quantity: mainEntry.quantity - 1 }));
      response = await firstValueFrom(this.decksApi.addCard(nextDeck.id, {
        scryfallId: entry.card.scryfallId,
        quantity: 1,
        section: target,
      }));
      return this.ensureDeckCardsLoaded(response.deck);
    }

    response = await firstValueFrom(this.decksApi.updateCard(nextDeck.id, mainEntry.id, { section: target }));
    return this.ensureDeckCardsLoaded(response.deck);
  }

  private sectionLabel(section: DeckSection): string {
    switch (section) {
      case 'commander':
        return 'commander';
      case 'sideboard':
        return 'sideboard';
      case 'maybeboard':
        return 'considering';
      default:
        return 'main';
    }
  }

  private async refreshTokens(deckId: string): Promise<void> {
    try {
      const response = await firstValueFrom(this.decksApi.editorTokens(deckId));
      this.tokens.set(this.resolveEditorTokens(response));
      this.unresolvedTokens.set(response.unresolved);
    } catch {
      this.tokens.set([]);
      this.unresolvedTokens.set([]);
    }
  }

  private async preloadInitialCommanderImages(deck: Deck): Promise<void> {
    const commanderImageUrls = await Promise.all(deckCommanders(deck).map(async (commander) => [
      await this.imageCache.resolve(commander),
      bestCardArtImage(commander),
    ]));

    await Promise.all(commanderImageUrls.flat().map((imageUrl) => (
      this.imagePreloadQueue.preload(imageUrl, 'critical')
    )));
  }

  private resolveEditorTokens(response: DeckEditorTokensResponse): DeckToken[] {
    return response.data.flatMap((entry) => {
      const token = response.tokens[entry.tokenRef];
      if (!token) {
        return [];
      }

      return [{
        sourceCard: entry.sourceCard,
        token,
        resolved: true as const,
      }];
    });
  }

  private refreshTokensIfPlayableCardsChanged(previousDeck: Deck | null | undefined, nextDeck: Deck): void {
    if (this.playableTokenSourceSignature(previousDeck) === this.playableTokenSourceSignature(nextDeck)) {
      return;
    }

    void this.refreshTokens(nextDeck.id);
  }

  private playableTokenSourceSignature(deck: Deck | null | undefined): string {
    return this.deckCardsOf(deck)
      .filter((entry) => isPlayableDeckEntry(entry))
      .map((entry) => `${entry.section}:${entry.card.scryfallId}:${entry.quantity}`)
      .sort((left, right) => left.localeCompare(right))
      .join('|');
  }

  private async loadPrintVersions(entry: DeckCard): Promise<void> {
    const currentDeck = this.deck();
    if (!currentDeck) {
      return;
    }

    this.loadingPrintVersions.set(true);
    try {
      const response = await firstValueFrom(this.decksApi.printings(currentDeck.id, entry.id));
      this.printVersionOptions.set(response.data);
    } catch (error) {
      this.error.set(this.apiErrorMessage(error, 'Could not load print versions.'));
      this.printVersionOptions.set([]);
    } finally {
      this.loadingPrintVersions.set(false);
    }
  }

  private scheduleBackendValidation(deckId: string): void {
    this.cancelScheduledValidation();
    this.validationRequest++;
    this.validationTimer = setTimeout(() => {
      this.validationTimer = null;
      void this.refreshBackendValidation(deckId);
    }, 200);
  }

  private cancelScheduledValidation(): void {
    if (this.validationTimer !== null) {
      clearTimeout(this.validationTimer);
      this.validationTimer = null;
    }
  }

  private async refreshBackendValidation(deckId: string): Promise<void> {
    this.cancelScheduledValidation();
    const request = ++this.validationRequest;
    try {
      const response = await firstValueFrom(this.decksApi.validateCommander(deckId));
      if (request !== this.validationRequest || this.deck()?.id !== deckId) {
        return;
      }
      const deck = this.deck();
      if (deck && deck.valid !== response.valid) {
        this.deck.set({ ...deck, valid: response.valid });
      }
      this.validation.set(response);
      this.validationStatus.set('ready');
    } catch {
      if (request !== this.validationRequest || this.deck()?.id !== deckId) {
        return;
      }
      this.validation.set(null);
      this.validationStatus.set('unavailable');
    }
  }

  private async refreshBracket(deckId: string): Promise<void> {
    const requestId = ++this.bracketRequestId;
    try {
      const analysis = await firstValueFrom(this.decksApi.bracketAnalysis(deckId));
      if (requestId === this.bracketRequestId) {
        this.bracket.set(analysis.bracket ?? null);
      }
    } catch {
      if (requestId === this.bracketRequestId) {
        this.bracket.set(null);
      }
    }
  }

  private async reloadDeckCards(deckId: string, historySource?: string): Promise<void> {
    try {
      const response = await firstValueFrom(this.decksApi.get(deckId));
      this.deck.set(response.deck);
      this.drawOpeningHand(response.deck);
      void this.refreshBracket(response.deck.id);
      if (historySource) {
        this.recordHistory(response.deck, historySource);
      }
    } catch {
      return;
    }
  }

  private cardMenuAmount(): number {
    return this.cardMenu()?.amount ?? 1;
  }

  private async addCopiesToMain(currentDeck: Deck, card: Card, amount: number) {
    const existingEntry = (currentDeck.cards ?? []).find((entry) => (
      entry.section === 'main' && entry.card.name.trim().toLowerCase() === card.name.trim().toLowerCase()
    ));

    if (existingEntry) {
      return firstValueFrom(this.decksApi.updateCard(currentDeck.id, existingEntry.id, {
        quantity: existingEntry.quantity + amount,
      }));
    }

    return firstValueFrom(this.decksApi.addCard(currentDeck.id, {
      scryfallId: card.scryfallId,
      quantity: amount,
      section: 'main',
    }));
  }

  manaSourceCards(color: ManaSourceColor): readonly string[] {
    return this.manaSourceData().items[color];
  }

  private buildManaSourceProfiles(): Array<{
    color: 'W' | 'U' | 'B' | 'R' | 'G' | 'C';
    label: string;
    demandCount: number;
    demandPercent: number;
    sourceCount: number;
    sourcePercent: number;
  }> {
    const demandProfiles = this.analysis().colorProfiles;
    const deckColors = this.deckColorIdentity();
    return manaSourceProfilesForIdentity(this.manaSourceData().counts, demandProfiles, deckColors);
  }

  private buildManaSourceDonutBackground(): string {
    const profiles = this.manaSourceProfiles();
    if (profiles.length === 0) {
      return 'conic-gradient(rgb(var(--cz-text-rgb) / 8%) 0deg 360deg)';
    }

    const palette: Record<'W' | 'U' | 'B' | 'R' | 'G' | 'C', string> = {
      W: '#f1ebac',
      U: '#9fc4ec',
      B: '#8a7f84',
      R: '#e29a79',
      G: '#8fbe78',
      C: '#d8d8d8',
    };

    let cursor = 0;
    const stops = profiles.map((profile) => {
      const start = cursor;
      const width = Math.max(profile.sourcePercent, profile.sourceCount > 0 ? 2 : 0);
      cursor += width;
      return `${palette[profile.color]} ${start}% ${Math.min(cursor, 100)}%`;
    });

    return `conic-gradient(${stops.join(', ')})`;
  }

  private isSpellEntry(entry: DeckCard): boolean {
    const typeLine = resolvedDeckCardTypeLine(entry);
    return typeLine.includes('instant') || typeLine.includes('sorcery');
  }

  private normalizeMissingSection(section: string): DeckSection {
    if (section === 'commander' || section === 'sideboard' || section === 'maybeboard') {
      return section;
    }

    return 'main';
  }

  private deckCardsOf(deck: Deck | null | undefined): DeckCard[] {
    return Array.isArray(deck?.cards) ? deck.cards : [];
  }

  private async ensureDeckCardsLoaded(deck: Deck): Promise<Deck> {
    if (Array.isArray(deck.cards)) {
      return deck;
    }

    const response = await firstValueFrom(this.decksApi.get(deck.id));
    return response.deck;
  }

  private deckColorIdentity(): Array<'W' | 'U' | 'B' | 'R' | 'G'> {
    const commanderColors = this.commanderColorIdentity();
    if (this.commanderCards().length > 0) {
      return commanderColors;
    }

    return ['W', 'U', 'B', 'R', 'G'].filter((color) => (
      this.analysis().colorProfiles.some((profile) => profile.color === color && profile.count > 0)
    )) as Array<'W' | 'U' | 'B' | 'R' | 'G'>;
  }

  private commanderColorIdentitySymbols(): string[] {
    if (this.commanderCards().length === 0) {
      return [];
    }

    const commanderColors = this.commanderColorIdentity();
    if (commanderColors.length > 0) {
      return commanderColors;
    }

    return ['1'];
  }

  private commanderColorIdentity(): Array<'W' | 'U' | 'B' | 'R' | 'G'> {
    const colors = new Set<'W' | 'U' | 'B' | 'R' | 'G'>();
    for (const entry of this.commanderCards()) {
      for (const color of entry.card.colorIdentity ?? []) {
        if (color === 'W' || color === 'U' || color === 'B' || color === 'R' || color === 'G') {
          colors.add(color);
        }
      }
    }

    return Array.from(colors);
  }

  private isManaSourceCard(entry: DeckCard): boolean {
    if (hasType(entry, 'land')) {
      return true;
    }

    if (this.isSpellEntry(entry)) {
      return false;
    }

    const oracle = entry.card.oracleText?.toLowerCase() ?? '';
    return /add /.test(oracle) || /treasure token/.test(oracle);
  }

  private isMdfcLandEntry(entry: DeckCard): boolean {
    return entry.card.layout === 'modal_dfc' && hasType(entry, 'land');
  }

  private manaSourceColors(entry: DeckCard, deckColors: Array<'W' | 'U' | 'B' | 'R' | 'G'>): Array<'W' | 'U' | 'B' | 'R' | 'G' | 'C'> {
    const colors = new Set<'W' | 'U' | 'B' | 'R' | 'G' | 'C'>();
    const typeLine = resolvedDeckCardTypeLine(entry);
    const oracle = entry.card.oracleText?.toLowerCase() ?? '';
    const basicTypes: Record<'W' | 'U' | 'B' | 'R' | 'G', string> = {
      W: 'plains',
      U: 'island',
      B: 'swamp',
      R: 'mountain',
      G: 'forest',
    };

    for (const [color, basicType] of Object.entries(basicTypes) as Array<['W' | 'U' | 'B' | 'R' | 'G', string]>) {
      if (typeLine.includes(basicType) || oracle.includes(`{${color.toLowerCase()}}`) || oracle.includes(`{${color}}`) || oracle.includes(basicType)) {
        colors.add(color);
      }
    }

    if (/any color in your commander's color identity/.test(oracle)) {
      for (const color of (deckColors.length > 0 ? deckColors : ['W', 'U', 'B', 'R', 'G'] as const)) {
        colors.add(color);
      }
    } else if (/any color|mana of any type/.test(oracle)) {
      for (const color of ['W', 'U', 'B', 'R', 'G'] as const) {
        colors.add(color);
      }
    }

    if (oracle.includes('{c}') || /colorless|mana of any type/.test(oracle)) {
      colors.add('C');
    }

    for (const color of entry.card.colorIdentity ?? []) {
      if (color === 'W' || color === 'U' || color === 'B' || color === 'R' || color === 'G') {
        colors.add(color);
      }
    }

    return Array.from(colors);
  }

  private normalizeQuantity(value: unknown): number {
    const parsed = Number.parseInt(String(value ?? '1'), 10);
    return Number.isFinite(parsed) && parsed > 0 ? parsed : 1;
  }

  private localizedLanguageName(code: SupportedCardLanguageCode): string {
    return this.i18n.languageName(code);
  }

  private printVersionCardsForSelectedLanguage(): Card[] {
    const cards = this.printVersionOptions();
    const preferredLanguage = this.languagePreferences.cardLanguage();
    const preferredCards = cards.filter((card) => this.printVersionLanguage(card) === preferredLanguage);
    const visibleCards = preferredCards.length > 0
      ? preferredCards
      : cards.filter((card) => this.printVersionLanguage(card) === 'en');
    const initial = this.printVersionInitialCard() ?? this.printVersionEntry()?.card;

    if (initial && cards.length > 0 && !visibleCards.some((card) => card.scryfallId === initial.scryfallId)) {
      return [initial, ...visibleCards];
    }

    return visibleCards;
  }

  private printVersionLanguage(card: Card): SupportedCardLanguageCode | null {
    const language = card.lang?.trim().toLowerCase();
    return language && this.isSupportedPrintLanguage(language) ? language : null;
  }

  private isSupportedPrintLanguage(language: string): language is SupportedCardLanguageCode {
    return (SUPPORTED_CARD_LANGUAGE_CODES as readonly string[]).includes(language);
  }

  private updatePreviewPosition(pointer: PointerPosition, card: Card, imageUrl: string | null): void {
    const width = 280;
    const height = 390;
    const margin = 18;
    const left = pointer.x + width + margin < window.innerWidth ? pointer.x + margin : Math.max(12, pointer.x - width - margin);
    const top = Math.min(Math.max(12, pointer.y - 26), Math.max(12, window.innerHeight - height - 12));
    this.cardPreview.set({ card, imageUrl, top, left });
  }

  private updateActivePreviewPosition(card: Card, imageUrl: string | null): void {
    const anchor = this.lastPreviewAnchor;
    if (anchor?.isConnected) {
      this.updatePreviewPositionBesideRow(anchor, card, imageUrl);
      return;
    }

    this.lastPreviewAnchor = null;
    if (this.lastPreviewPointer) {
      this.updatePreviewPosition(this.lastPreviewPointer, card, imageUrl);
    }
  }

  private updatePreviewPositionBesideRow(anchor: HTMLElement, card: Card, imageUrl: string | null): void {
    const bounds = anchor.getBoundingClientRect();
    const margin = 12;
    const gap = 12;
    const isBattle = isLandscapeCardFace(card, this.isFaceFlipped(card) ? 1 : 0);
    const maxWidth = isBattle ? 384 : 280;
    const width = Math.min(maxWidth, Math.max(0, window.innerWidth - margin * 2));
    const height = isBattle ? width * (488 / 680) : width * (680 / 488);
    const rightPosition = bounds.right + gap;
    const left = rightPosition + width <= window.innerWidth - margin
      ? rightPosition
      : Math.max(margin, bounds.left - width - gap);
    const maxTop = Math.max(margin, window.innerHeight - height - margin);
    const top = Math.min(Math.max(margin, bounds.top), maxTop);

    this.cardPreview.set({ card, imageUrl, top, left });
  }

  private async resolvePreviewImage(card: Card): Promise<void> {
    const faceImage = bestCardFaceImage(this.displayCardFace(card));
    if (faceImage !== null) {
      if (this.cardPreview()?.card.scryfallId === card.scryfallId) {
        this.updateActivePreviewPosition(card, faceImage);
      }
      return;
    }

    const imageUrl = await this.imageCache.resolve(card);
    if (this.cardPreview()?.card.scryfallId === card.scryfallId) {
      this.updateActivePreviewPosition(card, imageUrl);
    }
  }

  private cardsBySection(section: DeckSection): DeckCard[] {
    return (this.deck()?.cards ?? []).filter((entry) => entry.section === section);
  }

  private cardMenuPosition(event: MouseEvent): { top: number; left: number } {
    const width = this.shouldShowCardMenuImagePreview()
      ? CARD_MENU_WIDTH + CARD_MENU_POPOVER_GAP + CARD_MENU_IMAGE_PREVIEW_WIDTH
      : CARD_MENU_WIDTH;
    const margin = 12;
    const height = Math.min(CARD_MENU_HEIGHT, Math.max(0, window.innerHeight - margin * 2));
    const shouldCenter = !this.shouldShowCardMenuImagePreview() && (window.innerWidth <= 720 || window.innerHeight <= 640);
    const maxLeft = Math.max(margin, window.innerWidth - width - margin);
    const maxTop = Math.max(margin, window.innerHeight - height - margin);

    if (shouldCenter) {
      return {
        left: Math.max(margin, Math.min((window.innerWidth - width) / 2, maxLeft)),
        top: Math.max(margin, Math.min((window.innerHeight - height) / 2, maxTop)),
      };
    }

    return {
      left: Math.min(Math.max(margin, event.clientX + 10), maxLeft),
      top: Math.min(Math.max(margin, event.clientY + 10), maxTop),
    };
  }

  private shouldShowCardMenuImagePreview(): boolean {
    return this.viewMode() === 'text' && window.innerWidth >= 768 && window.innerHeight > 640;
  }

  isFaceFlipped(card: Card): boolean {
    return this.flippedFaces()[card.scryfallId] ?? false;
  }

  private displayCardFace(card: Card): CardFace | null {
    return cardDisplayFace(card, this.isFaceFlipped(card));
  }

  private deckFormatKey(): string {
    const raw = (this.deck()?.format ?? 'commander').trim().toLowerCase();
    return raw.replace(/[\s-]+/g, '_');
  }

  private apiErrorMessage(error: unknown, fallback: string): string {
    if (error instanceof HttpErrorResponse && typeof error.error?.error === 'string' && error.error.error.trim()) {
      return error.error.error;
    }

    if (error instanceof Error && error.message.trim()) {
      return error.message;
    }

    return fallback;
  }

}

function hasType(entry: DeckCard, type: string): boolean {
  return new RegExp(`(^|\\s)${type}(\\s|$)`, 'i').test(resolvedDeckCardTypeLine(entry));
}

function hasMaindeckType(entry: DeckCard, type: string): boolean {
  return entry.section === 'main' && hasType(entry, type);
}

function sortCardsWithinSection(cards: DeckCard[]): DeckCard[] {
  return [...cards].sort(compareCardsWithinSection);
}

function compareCardsWithinSection(left: DeckCard, right: DeckCard): number {
  const nameOrder = left.card.name.localeCompare(right.card.name);
  if (nameOrder !== 0) {
    return nameOrder;
  }

  const leftTypes = cardTypeSortParts(left);
  const rightTypes = cardTypeSortParts(right);
  const subtypeOrder = leftTypes.subtype.localeCompare(rightTypes.subtype);
  if (subtypeOrder !== 0) {
    return subtypeOrder;
  }

  const primaryTypeOrder = leftTypes.primaryType.localeCompare(rightTypes.primaryType);
  if (primaryTypeOrder !== 0) {
    return primaryTypeOrder;
  }

  return left.id.localeCompare(right.id);
}

function sortSideboardCards(cards: DeckCard[]): DeckCard[] {
  return [...cards].sort((left, right) => {
    const typeOrder = cardTypeGroupIndex(left) - cardTypeGroupIndex(right);
    if (typeOrder !== 0) {
      return typeOrder;
    }

    return compareCardsWithinSection(left, right);
  });
}

function cardTypeGroupIndex(entry: DeckCard): number {
  const index = CARD_TYPE_GROUPS.findIndex((group) => hasType(entry, group.type));

  return index === -1 ? CARD_TYPE_GROUPS.length : index;
}

function cardTypeSortParts(entry: DeckCard): { primaryType: string; subtype: string } {
  const typeLine = primaryTypeLinePart(resolvedDeckCardTypeLine(entry));
  const [primaryType = '', ...subtypeParts] = typeLine.split(/\s+(?:-|\u2013|\u2014)\s+/u);

  return {
    primaryType: normalizeSortText(primaryType),
    subtype: normalizeSortText(subtypeParts.join(' ')),
  };
}

function normalizeSortText(value: string): string {
  return value.trim().replace(/\s+/g, ' ');
}

function isPlayableDeckEntry(entry: DeckCard): boolean {
  return entry.section === 'commander' || entry.section === 'main';
}

function primaryTypeLinePart(typeLine: string): string {
  const [front] = typeLine.split('//').map((part) => part.trim());

  return front || typeLine.trim();
}
