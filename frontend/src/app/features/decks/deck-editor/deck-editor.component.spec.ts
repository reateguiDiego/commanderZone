import { HttpErrorResponse } from '@angular/common/http';
import { computed, importProvidersFrom, signal } from '@angular/core';
import { convertToParamMap } from '@angular/router';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { ActivatedRoute, Router, provideRouter } from '@angular/router';
import { ArrowLeft, Ban, BarChart3, Bell, Biohazard, BookmarkPlus, Bug, Building2, Camera, Check, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Circle, CircleHelp, CircleQuestionMark, CircleUserRound, Copy, Crown, Dices, DoorOpen, EllipsisVertical, Eye, EyeOff, FileDown, FileUp, Flag, FlaskConical, Folder, FolderPlus, Ghost, Gift, GitCompareArrows, Globe, Hammer, Heart, HeartHandshake, History, Image, Info, KeyRound, Layers3, LayoutGrid, Library, Link, Link2Off, List, LoaderCircle, Lock, LogIn, LogOut, LucideAngularModule, MapPin, Maximize2, Menu, MessageCircle, MessageSquare, Minus, MoonStar, MoreVertical, MoveDown, MoveUp, Palette, Pencil, Play, Plus, Radiation, RefreshCcw, Repeat, RotateCcw, RotateCw, Save, ScrollText, Search, SearchX, Send, Settings, ShieldAlert, ShieldCheck, Shuffle, Skull, SlidersHorizontal, Sparkles, Square, Sun, Swords, TabletSmartphone, Tickets, Trash, Trash2, TriangleAlert, Trophy, Unlink2, Upload, UserPlus, UserRoundX, Users, Vote, X, Zap } from 'lucide-angular';
import { Subject, of, throwError } from 'rxjs';
import { CardsApi } from '../../../core/api/cards.api';
import { DecksApi } from '../../../core/api/decks.api';
import { LoadingStore } from '../../../core/loading/loading.store';
import { AppShellI18nService } from '../../../core/localization/app-shell-i18n.service';
import { SupportedLanguageCode } from '../../../core/localization/language-preferences';
import { LanguagePreferencesService } from '../../../core/localization/language-preferences.service';
import { Card, CardFace } from '../../../core/models/card.model';
import { Deck, DeckCard, DeckSection } from '../../../core/models/deck.model';
import { PageHeaderStore } from '../../../core/ui/page-header.store';
import { DeckEditorComponent } from './deck-editor.component';
import { CardAutocompleteComponent } from '../../../shared/components/card-autocomplete/card-autocomplete.component';

type DecksApiMock = {
  get: ReturnType<typeof vi.fn>;
  getBySlug: ReturnType<typeof vi.fn>;
  analysis: ReturnType<typeof vi.fn>;
  bracketAnalysis: ReturnType<typeof vi.fn>;
  getDeckAdvancedAnalysis: ReturnType<typeof vi.fn>;
  importDecklist: ReturnType<typeof vi.fn>;
  tokens: ReturnType<typeof vi.fn>;
  editorTokens: ReturnType<typeof vi.fn>;
  validateCommander: ReturnType<typeof vi.fn>;
  updateCard: ReturnType<typeof vi.fn>;
  selectPrinting: ReturnType<typeof vi.fn>;
};

describe('DeckEditorComponent', () => {
  async function setup(
    routeParams: Record<string, string> = {},
    deck?: Deck,
    languageConfig: { cardLanguage?: SupportedLanguageCode; appLanguage?: SupportedLanguageCode } = {},
    decksApiOverrides: Partial<DecksApiMock> = {},
  ) {
    const cardLanguage = signal<SupportedLanguageCode>(languageConfig.cardLanguage ?? 'en');
    const appLanguage = signal<SupportedLanguageCode>(languageConfig.appLanguage ?? 'en');
    const decksApi: DecksApiMock = {
      get: vi.fn().mockReturnValue(of({ deck })),
      getBySlug: vi.fn().mockReturnValue(of({ deck })),
      analysis: vi.fn(),
      bracketAnalysis: vi.fn().mockReturnValue(of({ bracket: buildBracketEstimate(3, 'Upgraded') })),
      getDeckAdvancedAnalysis: vi.fn(),
      importDecklist: vi.fn().mockReturnValue(of({ deck: deck ?? buildDeckWithSingleCard(), missing: [], summary: { parsedCards: 1, importedCards: 1 } })),
      tokens: vi.fn().mockReturnValue(of({ data: [], unresolved: [] })),
      editorTokens: vi.fn().mockReturnValue(of({ data: [], tokens: {}, unresolved: [], snapshot: editorTokenSnapshot() })),
      validateCommander: vi.fn().mockReturnValue(of(validCommanderValidation())),
      updateCard: vi.fn(),
      selectPrinting: vi.fn(),
      ...decksApiOverrides,
    };
    const languagePreferencesMock = {
      cardLanguage,
      appLanguage,
    };
    const i18nMock = {
      locale: computed(() => appLanguage() === 'es' ? 'es' : 'en'),
      languageName: (code: SupportedLanguageCode) => languageNamesForLocale(appLanguage() === 'es' ? 'es' : 'en')[code],
    };

    await TestBed.configureTestingModule({
      imports: [DeckEditorComponent],
      providers: [
        provideRouter([]),
        importProvidersFrom(LucideAngularModule.pick({ ArrowLeft, Ban, BarChart3, Bell, Biohazard, BookmarkPlus, Bug, Building2, Camera, Check, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Circle, CircleHelp, CircleQuestionMark, CircleUserRound, Copy, Crown, Dices, DoorOpen, EllipsisVertical, Eye, EyeOff, FileDown, FileUp, Flag, FlaskConical, Folder, FolderPlus, Ghost, Gift, GitCompareArrows, Globe, Hammer, Heart, HeartHandshake, History, Image, Info, KeyRound, Layers3, LayoutGrid, Library, Link, Link2Off, List, LoaderCircle, Lock, LogIn, LogOut, MapPin, Maximize2, Menu, MessageCircle, MessageSquare, Minus, MoonStar, MoreVertical, MoveDown, MoveUp, Palette, Pencil, Play, Plus, Radiation, RefreshCcw, Repeat, RotateCcw, RotateCw, Save, ScrollText, Search, SearchX, Send, Settings, ShieldAlert, ShieldCheck, Shuffle, Skull, SlidersHorizontal, Sparkles, Square, Sun, Swords, TabletSmartphone, Tickets, Trash, Trash2, TriangleAlert, Trophy, Unlink2, Upload, UserPlus, UserRoundX, Users, Vote, X, Zap })),
        { provide: CardsApi, useValue: { search: vi.fn().mockReturnValue(of({ data: [] })), image: vi.fn() } },
        { provide: DecksApi, useValue: decksApi },
        { provide: LanguagePreferencesService, useValue: languagePreferencesMock },
        { provide: AppShellI18nService, useValue: i18nMock },
        {
          provide: ActivatedRoute,
          useValue: { snapshot: { paramMap: convertToParamMap(routeParams) } },
        },
      ],
    }).compileComponents();

    return { decksApi, router: TestBed.inject(Router) };
  }

  afterEach(() => {
    vi.unstubAllGlobals();
    localStorage.removeItem('community.deckViewer.viewMode');
  });

  it('shows a missing deck slug error without a route identifier', async () => {
    await setup();
    const fixture = TestBed.createComponent(DeckEditorComponent);

    expect(fixture.componentInstance.store.error()).toBe('errors.runtime.missing-deck-slug');
  });

  it('navigates to the not found page when the deck API returns 404', async () => {
    const { router } = await setup(
      { id: 'missing-deck' },
      undefined,
      {},
      {
        getBySlug: vi.fn().mockReturnValue(throwError(() => new HttpErrorResponse({ status: 404 }))),
      },
    );
    const navigateSpy = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();

    expect(navigateSpy).toHaveBeenCalledWith('/404', { replaceUrl: true });
  });

  it('loads the editor deck by slug', async () => {
    const { decksApi } = await setup({ slug: 'atraxa-control-a7f3c9d2' }, buildDeckWithSingleCard({
      slug: 'atraxa-control-a7f3c9d2',
    }));
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();

    expect(decksApi.getBySlug).toHaveBeenCalledWith('atraxa-control-a7f3c9d2');
  });

  it('loads the commander bracket from basic analysis', async () => {
    const { decksApi } = await setup({ id: 'deck-1' }, buildDeckWithSingleCard());
    const fixture = TestBed.createComponent(DeckEditorComponent);
    fixture.detectChanges();

    await vi.waitFor(() => expect(decksApi.bracketAnalysis).toHaveBeenCalledWith('deck-1'));
    await vi.waitFor(() => expect(fixture.componentInstance.store.bracket()?.bracket).toBe(3));

    expect(fixture.componentInstance.store.bracket()?.label).toBe('Upgraded');
    expect(decksApi.getDeckAdvancedAnalysis).not.toHaveBeenCalled();
  });

  it('does not render the commander bracket for an invalid deck', async () => {
    await setup({ id: 'deck-1' }, buildDeckWithSingleCard({ valid: false }), {}, {
      validateCommander: vi.fn().mockReturnValue(of({ ...validCommanderValidation(), valid: false })),
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);
    fixture.detectChanges();

    await vi.waitFor(() => expect(fixture.componentInstance.store.bracket()?.bracket).toBe(3));
    fixture.detectChanges();

    expect(fixture.componentInstance.store.visibleBracket()).toBeNull();
    expect(fixture.nativeElement.querySelector('app-bracket-pill')).toBeNull();
  });

  it('keeps analysis available and reports errors for an invalid deck', async () => {
    await setup({ id: 'deck-1' }, buildDeckWithSingleCard({ valid: false }), {}, {
      validateCommander: vi.fn().mockReturnValue(of({
        ...validCommanderValidation(),
        valid: false,
        errors: [{ code: 'deck.size.invalid', title: 'Invalid size', detail: 'Invalid size.', cards: [] }],
      })),
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);
    await fixture.componentInstance.store.load();
    fixture.detectChanges();

    expect(fixture.componentInstance.tabItems().map((item) => item.id)).toContain('analysis');
    expect(fixture.componentInstance.store.visibleActiveTab()).toBe('analysis');
    expect(fixture.nativeElement.querySelector('app-deck-validation-report .validation-report')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('app-deck-analysis-panel')).not.toBeNull();
  });

  it('ignores validation responses from an earlier edit', async () => {
    const { decksApi } = await setup({ id: 'deck-1' }, buildDeckWithSingleCard());
    const fixture = TestBed.createComponent(DeckEditorComponent);
    const store = fixture.componentInstance.store;
    await store.load();

    const earlier = new Subject<ReturnType<typeof validCommanderValidation>>();
    const latest = new Subject<ReturnType<typeof validCommanderValidation>>();
    decksApi.validateCommander.mockReturnValueOnce(earlier).mockReturnValueOnce(latest);
    const firstCheck = store.validate('deck-1');
    const secondCheck = store.validate('deck-1');
    expect(store.validationStatus()).toBe('ready');

    latest.next(validCommanderValidation());
    await secondCheck;
    earlier.next({ ...validCommanderValidation(), valid: false });
    await firstCheck;

    expect(store.validationStatus()).toBe('ready');
    expect(store.validation()?.valid).toBe(true);
  });

  it('offers a retry when validation fails without hiding the editor', async () => {
    const { decksApi } = await setup({ id: 'deck-1' }, buildDeckWithSingleCard());
    const fixture = TestBed.createComponent(DeckEditorComponent);
    const store = fixture.componentInstance.store;
    await store.load();
    decksApi.validateCommander.mockReturnValueOnce(throwError(() => new Error('Offline')));

    await store.validate('deck-1');
    fixture.detectChanges();
    expect(store.validationStatus()).toBe('unavailable');
    expect(store.error()).toBeNull();
    expect(fixture.nativeElement.querySelector('app-deck-validation-report button')).not.toBeNull();

    await store.validate('deck-1');
    expect(store.validationStatus()).toBe('ready');
  });

  it('debounces validation after edits and retains the previous report', async () => {
    const { decksApi } = await setup({ id: 'deck-1' }, buildDeckWithSingleCard());
    const fixture = TestBed.createComponent(DeckEditorComponent);
    const store = fixture.componentInstance.store;
    await store.load();
    decksApi.validateCommander.mockClear();
    vi.useFakeTimers();
    try {
      store.decklist = '1 Sol Ring';
      await store.importDeck('deck-1');
      store.decklist = '1 Sol Ring';
      await store.importDeck('deck-1');
      expect(store.validationStatus()).toBe('ready');
      await vi.advanceTimersByTimeAsync(199);
      expect(decksApi.validateCommander).not.toHaveBeenCalled();
      await vi.advanceTimersByTimeAsync(1);
      expect(decksApi.validateCommander).toHaveBeenCalledTimes(1);
    } finally {
      vi.useRealTimers();
    }
  });

  it('marks affected cards in both views and hides a valid report', async () => {
    await setup({ id: 'deck-1' }, buildDeckWithSingleCard());
    const fixture = TestBed.createComponent(DeckEditorComponent);
    const store = fixture.componentInstance.store;
    await store.load();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('app-deck-validation-report .validation-report')).toBeNull();
    const entryId = store.deck()!.cards![0].id;
    store.validation.set({
      ...validCommanderValidation(),
      valid: false,
      errors: [{
        code: 'card.color_identity_violation', title: '', detail: '',
        cards: ['Original name'], deckCardIds: [entryId],
      }],
    });
    store.setViewMode('text');
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.deck-card-row--invalid')).not.toBeNull();
    store.setViewMode('spoiler');
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.spoiler-card--invalid')).not.toBeNull();
    expect(TestBed.inject(PageHeaderStore).state()?.titleWarning?.tooltip).toBeUndefined();
  });

  it('asks to reload the page when analysis has no data', async () => {
    await setup({ id: 'deck-1' }, buildDeckWithSingleCard({ cards: [] }));
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();
    fixture.detectChanges();

    const panel = fixture.nativeElement.querySelector('app-deck-analysis-panel') as HTMLElement | null;

    expect(panel).not.toBeNull();
    expect(panel?.textContent).toContain('Reload the page to get analysis data.');
    expect(fixture.nativeElement.querySelector(
      'app-deck-section-navigation .analysis-advanced-button',
    )).not.toBeNull();
  });

  it('keeps the page loading until the commander bracket request completes', async () => {
    const bracketResponse = new Subject<{ bracket: ReturnType<typeof buildBracketEstimate> }>();
    await setup({ id: 'deck-1' }, buildDeckWithSingleCard(), {}, {
      bracketAnalysis: vi.fn().mockReturnValue(bracketResponse.asObservable()),
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);
    fixture.detectChanges();
    const loading = TestBed.inject(LoadingStore);

    await vi.waitFor(() => expect(fixture.componentInstance.store.deck()?.id).toBe('deck-1'));
    expect(fixture.componentInstance.store.loading()).toBe(true);
    expect(loading.blocking()).toBe(true);
    expect(fixture.nativeElement.querySelector('app-global-loader')).toBeNull();

    bracketResponse.next({ bracket: buildBracketEstimate(3, 'Upgraded') });
    bracketResponse.complete();

    await vi.waitFor(() => expect(fixture.componentInstance.store.loading()).toBe(false));
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('app-global-loader')).toBeNull();
    expect(loading.blocking()).toBe(false);
    expect(TestBed.inject(PageHeaderStore).state()?.bracket?.bracket).toBe(3);

    loading.setGlobalOverlayVisible(true);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.deck-editor-content--loading')).not.toBeNull();

    loading.setGlobalOverlayVisible(false);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.deck-editor-content--loading')).toBeNull();
  });

  it('keeps the deck header stable when basic analysis has no bracket', async () => {
    await setup({ id: 'deck-1' }, buildDeckWithSingleCard(), {}, {
      bracketAnalysis: vi.fn().mockReturnValue(of({ bracket: null })),
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);
    fixture.detectChanges();

    await vi.waitFor(() => expect(TestBed.inject(PageHeaderStore).state()?.title).toBe('Print deck'));

    expect(fixture.componentInstance.store.bracket()).toBeNull();
    expect(TestBed.inject(PageHeaderStore).state()?.bracket).toBeNull();
    expect(fixture.nativeElement.querySelector('app-bracket-pill')).toBeNull();
  });

  it('renders the advanced analysis action without replacing the basic analysis panel', async () => {
    const deck = buildDeckWithSingleCard({
      slug: 'atraxa-control-a7f3c9d2',
    });
    const { decksApi } = await setup({ slug: 'atraxa-control-a7f3c9d2' }, buildDeckWithSingleCard({
      slug: 'atraxa-control-a7f3c9d2',
    }));
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();
    fixture.detectChanges();

    const action = fixture.nativeElement.querySelector('.analysis-advanced-button') as HTMLAnchorElement | null;

    expect(action).not.toBeNull();
    expect(action?.textContent).toContain('Advanced Analysis');
    expect(action?.getAttribute('href')).toBe('/decks/atraxa-control-a7f3c9d2/analysis');
    expect(fixture.componentInstance.advancedAnalysisState(deck)).toEqual({
      deck,
      routeIdentifier: 'atraxa-control-a7f3c9d2',
    });
    expect(fixture.nativeElement.querySelector('app-deck-analysis-panel')).not.toBeNull();
    expect(decksApi.getDeckAdvancedAnalysis).not.toHaveBeenCalled();
  });

  it('navigates to advanced analysis from the analysis tab action', async () => {
    await setup({ slug: 'atraxa-control-a7f3c9d2' }, buildDeckWithSingleCard({
      slug: 'atraxa-control-a7f3c9d2',
    }));
    const router = TestBed.inject(Router);
    const navigateByUrlSpy = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();
    fixture.detectChanges();

    const action = fixture.nativeElement.querySelector('.analysis-advanced-button') as HTMLAnchorElement;
    action.click();

    expect(navigateByUrlSpy).toHaveBeenCalled();
    const target = navigateByUrlSpy.mock.calls[0]?.[0];
    const url = typeof target === 'string' ? target : router.serializeUrl(target);
    expect(url).toBe('/decks/atraxa-control-a7f3c9d2/analysis');
  });

  it('only offers advanced analysis on the analysis tab', async () => {
    await setup({ id: 'deck-1' }, buildDeckWithSingleCard());
    const fixture = TestBed.createComponent(DeckEditorComponent);
    await fixture.componentInstance.store.load();
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('.analysis-advanced-button')).toBeTruthy();
    fixture.componentInstance.selectDeckTab('history');
    fixture.detectChanges();
    await fixture.whenRenderingDone();
    expect(fixture.nativeElement.querySelector('.analysis-advanced-button')).toBeNull();

    fixture.componentInstance.selectDeckTab('analysis');
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.analysis-advanced-button')).toBeTruthy();
  });

  it('redirects a legacy UUID editor URL to the deck slug after loading', async () => {
    const legacyId = '00000000-0000-7000-8000-000000000001';
    const { router } = await setup({ slug: legacyId }, buildDeckWithSingleCard({
      id: legacyId,
      slug: 'atraxa-control-a7f3c9d2',
    }));
    const navigateSpy = vi.spyOn(router, 'navigate').mockResolvedValue(true);
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();

    expect(navigateSpy).toHaveBeenCalledWith(['/decks', 'atraxa-control-a7f3c9d2'], { replaceUrl: true });
  });

  it('requests deck tokens during the initial deck load', async () => {
    const { decksApi } = await setup({ id: 'deck-1' }, buildDeckWithSingleCard());
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();

    expect(decksApi.editorTokens).toHaveBeenCalledWith('deck-1');
    expect(decksApi.tokens).not.toHaveBeenCalled();
  });

  it('resolves compact editor token references into token rows', async () => {
    await setup({ id: 'deck-1' }, buildDeckWithSingleCard(), {}, {
      editorTokens: vi.fn().mockReturnValue(of({
        deckId: 'deck-1',
        data: [{
          sourceCard: { scryfallId: 'maker-scryfall-id', name: 'Treasure Maker', section: 'main' },
          tokenRef: 'scryfall:treasure-token',
          resolved: true,
        }],
        tokens: {
          'scryfall:treasure-token': card('Treasure Token', 'Token Artifact - Treasure'),
        },
        unresolved: [],
        snapshot: editorTokenSnapshot(),
      })),
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();

    expect(fixture.componentInstance.store.tokens()).toEqual([{
      sourceCard: { scryfallId: 'maker-scryfall-id', name: 'Treasure Maker', section: 'main' },
      token: card('Treasure Token', 'Token Artifact - Treasure'),
      resolved: true,
    }]);
  });

  it('sends the raw decklist text to the backend import endpoint', async () => {
    const deck = buildDeckWithSingleCard();
    const importedDeck = {
      ...deck,
      cards: [
        deckCard('commander-card', 'commander', card('Muldrotha, the Gravetide', 'Legendary Creature')),
        deckCard('main-card', 'main', card('Arcane Signet', 'Artifact')),
      ],
    };
    const { decksApi } = await setup({ id: 'deck-1' }, deck, {}, {
      importDecklist: vi.fn().mockReturnValue(of({
        deck: importedDeck,
        missing: [],
        summary: {
          parsedCards: 2,
          importedCards: 2,
          totalCards: 2,
          resolvedCards: 2,
          missingCards: 0,
          commanderCount: 1,
          mainCount: 1,
          format: 'moxfield',
        },
      })),
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();
    fixture.componentInstance.store.decklist = `Commanders (1)
1 Muldrotha, the Gravetide

Deck
1 Arcane Signet`;

    await fixture.componentInstance.store.importDeck('deck-1');

    expect(decksApi.importDecklist).toHaveBeenCalledWith('deck-1', `Commanders (1)
1 Muldrotha, the Gravetide

Deck
1 Arcane Signet`, {}, expect.objectContaining({ activeVersionId: 'version-1' }));
  });

  it('clears the import draft on close and shows results after the blocking import', async () => {
    const deck = buildDeckWithSingleCard();
    const response = new Subject<{ deck: Deck; missing: string[] }>();
    const { decksApi } = await setup({ id: 'deck-1' }, deck, {}, {
      importDecklist: vi.fn().mockReturnValue(response),
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);
    const store = fixture.componentInstance.store;
    const loading = TestBed.inject(LoadingStore);
    await store.load();
    store.openImportModal();
    store.decklist = '1 Sol Ring';
    store.closeImportModal();
    store.openImportModal();
    expect(store.decklist).toBe('');
    expect(store.existingCardCount()).toBe(1);

    store.decklist = '1 Unknown';
    const importing = store.importDeck('deck-1');
    expect(store.importModalOpen()).toBe(false);
    expect(store.decklist).toBe('');
    expect(loading.blocking()).toBe(true);
    expect(store.importResult()).toBeNull();
    response.next({ deck, missing: ['Unknown'] });
    response.complete();
    await importing;
    expect(decksApi.importDecklist).toHaveBeenCalledWith('deck-1', '1 Unknown', {}, expect.objectContaining({ activeVersionId: 'version-1' }));
    expect(loading.blocking()).toBe(false);
    expect(store.importResult()).toMatchObject({ kind: 'success', missing: ['Unknown'] });
    store.closeImportResult();
    expect(store.importResult()).toBeNull();
  });

  it('warns about 119 playable cards even when all Archidekt entries resolve', async () => {
    const deck = buildDeckWithSingleCard();
    await setup({ id: 'deck-1' }, deck, {}, {
      importDecklist: vi.fn().mockReturnValue(of({
        deck,
        missing: [],
        summary: {
          format: 'archidekt', parsedCards: 86, totalCards: 119, importedCards: 119,
          resolvedCards: 119, missingCards: 0, commanderCount: 1, mainCount: 118, playableTotal: 119,
        },
      })),
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);
    const store = fixture.componentInstance.store;
    await store.load();
    store.decklist = '1x Ghyrson Starn, Kelermorph (40k) 124 [Commander{top}]\n118x Island (dft) 280 [Land]';
    await store.importDeck('deck-1');
    fixture.detectChanges();

    expect(store.importResult()).toMatchObject({
      kind: 'success', stats: { importedCards: 119, missingCards: 0, invalidSize: 119 },
    });
    expect(fixture.nativeElement.querySelector('.import-results [role="alert"]').textContent).toContain('119');
  });

  it('refreshes deck tokens only after playable card changes', async () => {
    const deck: Deck = {
      id: 'deck-1',
      name: 'Token refresh deck',
      format: 'commander',
      folderId: null,
      cards: [
        deckCard('main-card', 'main', card('Sol Ring', 'Artifact'), 1),
        deckCard('side-card', 'sideboard', card('Swan Song', 'Instant'), 1),
      ],
    };
    const sideboardUpdatedDeck: Deck = {
      ...deck,
      cards: [
        deckCard('main-card', 'main', card('Sol Ring', 'Artifact'), 1),
        deckCard('side-card', 'sideboard', card('Swan Song', 'Instant'), 2),
      ],
    };
    const mainUpdatedDeck: Deck = {
      ...deck,
      cards: [
        deckCard('main-card', 'main', card('Sol Ring', 'Artifact'), 2),
        deckCard('side-card', 'sideboard', card('Swan Song', 'Instant'), 2),
      ],
    };
    const { decksApi } = await setup({ id: 'deck-1' }, deck);
    decksApi.updateCard
      .mockReturnValueOnce(of({ deck: sideboardUpdatedDeck }))
      .mockReturnValueOnce(of({ deck: mainUpdatedDeck }));
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();
    decksApi.editorTokens.mockClear();

    const sideboardEntry = fixture.componentInstance.store.deck()?.cards?.find((entry) => entry.id === 'side-card');
    await fixture.componentInstance.store.addCardCopy(new MouseEvent('click'), sideboardEntry!);
    expect(decksApi.editorTokens).not.toHaveBeenCalled();

    const mainEntry = fixture.componentInstance.store.deck()?.cards?.find((entry) => entry.id === 'main-card');
    await fixture.componentInstance.store.addCardCopy(new MouseEvent('click'), mainEntry!);
    expect(decksApi.editorTokens).toHaveBeenCalledWith('deck-1');
  });

  it('loads raw decklist files into the editor import modal', async () => {
    await setup({ id: 'deck-1' }, buildDeckWithSingleCard());
    const fixture = TestBed.createComponent(DeckEditorComponent);

    class MockFileReader {
      result: string | ArrayBuffer | null = null;
      onload: ((this: FileReader, ev: ProgressEvent<FileReader>) => unknown) | null = null;

      readAsText(): void {
        this.result = 'About\nName Imported\n1 Arcane Signet';
        this.onload?.call(this as unknown as FileReader, {} as ProgressEvent<FileReader>);
      }
    }

    vi.stubGlobal('FileReader', MockFileReader);
    const input = document.createElement('input');
    Object.defineProperty(input, 'files', {
      value: [new File(['deck'], 'deck.dec', { type: 'text/plain' })],
    });

    fixture.componentInstance.store.loadDeckFile({ target: input } as unknown as Event);

    expect(fixture.componentInstance.store.decklist).toBe('About\nName Imported\n1 Arcane Signet');
    expect(input.value).toBe('');
  });

  it('accepts .dec files in the editor import input', async () => {
    await setup({ id: 'deck-1' }, buildDeckWithSingleCard());
    const fixture = TestBed.createComponent(DeckEditorComponent);
    await fixture.componentInstance.store.load();
    fixture.componentInstance.store.importModalOpen.set(true);
    fixture.detectChanges();

    const input = fixture.nativeElement.querySelector('input[type="file"]');

    expect(input).not.toBeNull();
    expect(input.getAttribute('accept')).toContain('.dec');
  });

  it('keeps sideboard cards grouped after lands', async () => {
    await setup({ id: 'deck-1' }, {
      id: 'deck-1',
      name: 'Test deck',
      format: 'commander',
      folderId: null,
      cards: [
        deckCard('main-land', 'main', card('Command Tower', 'Land')),
        deckCard('side-land', 'sideboard', card('Wastes', 'Basic Land')),
      ],
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();

    const groups = fixture.componentInstance.store.cardGroups();
    expect(groups.map((group) => group.id)).toEqual(['commander', 'land', 'sideboard']);
    expect(groups.find((group) => group.id === 'sideboard')?.cards[0].card.name).toBe('Wastes');
  });

  it('sorts sideboard cards by the same type order as deck sections', async () => {
    await setup({ id: 'deck-1' }, {
      id: 'deck-1',
      name: 'Sorted sideboard deck',
      format: 'commander',
      folderId: null,
      cards: [
        deckCard('side-land', 'sideboard', card('Temple Garden', 'Land')),
        deckCard('side-unknown', 'sideboard', card('Mystery Booster Card', 'Conspiracy')),
        deckCard('side-artifact', 'sideboard', card('Sol Ring', 'Artifact')),
        deckCard('side-creature', 'sideboard', card('Birds of Paradise', 'Creature')),
        deckCard('side-enchantment', 'sideboard', card('Rhystic Study', 'Enchantment')),
        deckCard('side-instant', 'sideboard', card('Swan Song', 'Instant')),
        deckCard('side-planeswalker', 'sideboard', card('Jace, the Mind Sculptor', 'Planeswalker')),
        deckCard('side-battle', 'sideboard', card('Invasion of Zendikar', 'Battle')),
        deckCard('side-sorcery', 'sideboard', card('Cultivate', 'Sorcery')),
      ],
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();

    const sideboardCards = fixture.componentInstance.store.cardGroups()
      .find((group) => group.id === 'sideboard')
      ?.cards
      .map((entry) => entry.card.name);
    const sideboardListCards = fixture.componentInstance.store.sideboardCards().map((entry) => entry.card.name);

    expect(sideboardCards).toEqual([
      'Jace, the Mind Sculptor',
      'Invasion of Zendikar',
      'Birds of Paradise',
      'Swan Song',
      'Cultivate',
      'Rhystic Study',
      'Sol Ring',
      'Temple Garden',
      'Mystery Booster Card',
    ]);
    expect(sideboardListCards).toEqual(sideboardCards);
  });

  it('sorts cards inside a section by name, subtype, and primary type', async () => {
    await setup({ id: 'deck-1' }, {
      id: 'deck-1',
      name: 'Sorted creature deck',
      format: 'commander',
      folderId: null,
      cards: [
        deckCard('same-zombie', 'main', card('Shared Name', 'Creature — Zombie')),
        deckCard('same-creature-angel', 'main', card('Shared Name', 'Creature — Angel')),
        deckCard('alpha-wizard', 'main', card('Alpha Name', 'Creature — Wizard')),
        deckCard('same-artifact-angel', 'main', card('Shared Name', 'Artifact Creature — Angel')),
      ],
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();

    const creatureCards = fixture.componentInstance.store.cardGroups()
      .find((group) => group.id === 'creature')
      ?.cards
      .map((entry) => entry.id);

    expect(creatureCards).toEqual([
      'alpha-wizard',
      'same-artifact-angel',
      'same-creature-angel',
      'same-zombie',
    ]);
  });

  it('counts only commander and main cards in the deck summary', async () => {
    await setup({ id: 'deck-1' }, {
      id: 'deck-1',
      name: 'Summary deck',
      format: 'commander',
      folderId: null,
      cards: [
        deckCard('commander-card', 'commander', card('Talrand, Sky Summoner', 'Legendary Creature'), 1),
        deckCard('main-card', 'main', card('Persistent Petitioners', 'Creature'), 99),
        deckCard('side-card', 'sideboard', card('Swan Song', 'Instant'), 10),
        deckCard('maybe-card', 'maybeboard', card('Cyclonic Rift', 'Instant'), 5),
      ],
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();
    fixture.detectChanges();

    const summaryText = (fixture.nativeElement.querySelector('.deck-summary-counts') as HTMLElement).textContent ?? '';

    expect(fixture.componentInstance.store.playableCardCount()).toBe(100);
    expect(fixture.componentInstance.store.playableSectionCount()).toBe(2);
    expect(summaryText).toContain('100 cards');
    expect(summaryText).toContain('2 sections');
  });

  it('uses shared compact tabs for the deck editor view mode', async () => {
    await setup({ id: 'deck-1' }, {
      id: 'deck-1',
      name: 'View mode deck',
      format: 'commander',
      folderId: null,
      cards: [deckCard('main-card', 'main', card('Sol Ring', 'Artifact'))],
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('app-deck-view-mode-select')).toBeNull();

    const options = Array.from(
      fixture.nativeElement.querySelectorAll('.deck-view-mode-tabs [role="tab"]'),
    ) as HTMLButtonElement[];
    const spoilerOption = options.find((option) => option.textContent?.includes('Spoiler'));

    expect(options.length).toBe(2);
    expect(spoilerOption).toBeDefined();

    spoilerOption?.click();
    fixture.detectChanges();

    expect(fixture.componentInstance.store.viewMode()).toBe('spoiler');
    expect(localStorage.getItem('community.deckViewer.viewMode')).toBe('spoiler');
    expect(spoilerOption?.getAttribute('aria-selected')).toBe('true');
  });

  it('restores the shared view preference when opening a personal deck', async () => {
    localStorage.setItem('community.deckViewer.viewMode', 'spoiler');
    await setup({ id: 'deck-1' }, buildDeckWithSingleCard());

    const fixture = TestBed.createComponent(DeckEditorComponent);
    expect(fixture.componentInstance.store.viewMode()).toBe('spoiler');
  });

  it('detects alternate faces from second face image data instead of split names', async () => {
    await setup({ id: 'deck-1' }, {
      id: 'deck-1',
      name: 'Faces deck',
      format: 'commander',
      folderId: null,
      cards: [
        deckCard('split-name-card', 'main', card('Wear // Tear', 'Instant')),
        deckCard('faced-card', 'main', {
          ...card('Birgi, God of Storytelling // Harnfel, Horn of Bounty', 'Legendary Creature // Legendary Artifact'),
          cardFaces: [
            cardFace('Birgi, God of Storytelling'),
            cardFace('Harnfel, Horn of Bounty'),
          ],
        }),
        deckCard('empty-faced-card', 'main', {
          ...card('Front // Empty Back', 'Creature // Creature'),
          cardFaces: [
            cardFace('Front'),
            cardFace('Empty Back', null),
          ],
        }),
      ],
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();

    const deckCards = fixture.componentInstance.store.deck()?.cards ?? [];

    expect(deckCards).toHaveLength(3);
    expect(fixture.componentInstance.store.hasAlternateFace(deckCards[0]!.card)).toBe(false);
    expect(fixture.componentInstance.store.hasAlternateFace(deckCards[1]!.card)).toBe(true);
    expect(fixture.componentInstance.store.hasAlternateFace(deckCards[2]!.card)).toBe(false);
  });

  it('shows only the front type line for cards with split type lines', async () => {
    await setup({ id: 'deck-1' }, {
      id: 'deck-1',
      name: 'Type line deck',
      format: 'commander',
      folderId: null,
      cards: [
        deckCard('main-mdfc', 'main', {
          ...card('Bala Ged Recovery // Bala Ged Sanctuary', 'Sorcery // Land', 'modal_dfc'),
          cardFaces: [
            cardFace('Bala Ged Recovery'),
            cardFace('Bala Ged Sanctuary'),
          ],
        }),
      ],
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();

    const deckCards = fixture.componentInstance.store.deck()?.cards ?? [];
    const deckCardEntry = deckCards[0];

    expect(deckCardEntry).toBeDefined();
    expect(fixture.componentInstance.store.displayCardTypeLine(deckCardEntry!.card)).toBe('Sorcery');
    fixture.componentInstance.store.toggleCardFace(new MouseEvent('click'), deckCardEntry!.card, { updatePreview: false });
    expect(fixture.componentInstance.store.displayCardTypeLine(deckCardEntry!.card)).toBe('Sorcery');
  });

  it('groups cards by the resolved front type line when the root type line is missing', async () => {
    await setup({ id: 'deck-1' }, {
      id: 'deck-1',
      name: 'Resolved type line deck',
      format: 'commander',
      folderId: null,
      cards: [
        deckCard('main-artifact-face', 'main', {
          ...card('Arcane Signet', ''),
          typeLine: null,
          cardFaces: [
            cardFace('Arcane Signet', '/cards/arcane-signet.jpg', 'Artifact'),
          ],
        }),
      ],
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();

    const groups = fixture.componentInstance.store.cardGroups();

    expect(groups.map((group) => group.id)).toContain('artifact');
    expect(groups.map((group) => group.id)).not.toContain('other');
    expect(groups.find((group) => group.id === 'artifact')?.cards[0]?.card.name).toBe('Arcane Signet');
  });

  it('groups localized type lines into the canonical deck sections', async () => {
    await setup({ id: 'deck-1' }, {
      id: 'deck-1',
      name: 'Localized type line deck',
      format: 'commander',
      folderId: null,
      cards: [
        deckCard('artifact-es', 'main', card('Arcane Signet', 'Artefacto')),
        deckCard('land-es', 'main', card('Bosque nevado', 'Tierra basica - Bosque')),
        deckCard('walker-es', 'main', card('Jace, escultor mental', 'Caminante de planos - Jace')),
      ],
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();

    const groups = fixture.componentInstance.store.cardGroups();

    expect(groups.find((group) => group.id === 'artifact')?.cards.map((entry) => entry.card.name)).toContain('Arcane Signet');
    expect(groups.find((group) => group.id === 'land')?.cards.map((entry) => entry.card.name)).toContain('Bosque nevado');
    expect(groups.find((group) => group.id === 'planeswalker')?.cards.map((entry) => entry.card.name)).toContain('Jace, escultor mental');
  });

  it('shows land quantity including modal double-faced lands assigned to other groups', async () => {
    await setup({ id: 'deck-1' }, {
      id: 'deck-1',
      name: 'Test deck',
      format: 'commander',
      folderId: null,
      cards: [
        deckCard('main-mdfc', 'main', card('Bala Ged Recovery // Bala Ged Sanctuary', 'Sorcery // Land', 'modal_dfc')),
        deckCard('main-land', 'main', card('Command Tower', 'Land')),
      ],
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();

    const landGroup = fixture.componentInstance.store.cardGroups().find((group) => group.id === 'land');
    expect(landGroup?.quantity).toBe(1);
    expect(landGroup?.detail).toBe('2 including MDFC');
  });

  it('balances card groups across text columns by estimated height', async () => {
    await setup({ id: 'deck-1' }, {
      id: 'deck-1',
      name: 'Balanced deck',
      format: 'commander',
      folderId: null,
      cards: [
        ...manyDeckCards('creature', 21, 'Creature'),
        ...manyDeckCards('instant', 14, 'Instant'),
        ...manyDeckCards('sorcery', 14, 'Sorcery'),
        ...manyDeckCards('enchantment', 7, 'Enchantment'),
        ...manyDeckCards('artifact', 9, 'Artifact'),
        ...manyDeckCards('land', 36, 'Land'),
      ],
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();

    const groups = fixture.componentInstance.store.cardGroups();
    const columns = fixture.componentInstance.store.cardColumns();
    const columnWeights = columns
      .map((column) => column.groups.reduce((total, group) => total + estimatedGroupWeight(group.id, group.quantity), 0));
    const flattenedColumnGroupIds = columns.flatMap((column) => column.groups.map((group) => group.id));

    expect(columnWeights).toHaveLength(2);
    expect(Math.abs(columnWeights[0] - columnWeights[1])).toBeLessThanOrEqual(8);
    expect(flattenedColumnGroupIds).toEqual(groups.map((group) => group.id));
  });

  it('closes transient deck editor overlays together', async () => {
    const testCard = card('Black Lotus', 'Artifact');
    await setup({ id: 'deck-1' }, {
      id: 'deck-1',
      name: 'Overlay deck',
      format: 'commander',
      folderId: null,
      cards: [deckCard('main-card', 'main', testCard)],
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);

    fixture.componentInstance.store.cardMenu.set({
      entryId: 'main-card',
      top: 10,
      left: 10,
      amount: 1,
      showImagePreview: true,
    });
    fixture.componentInstance.store.cardPreview.set({
      card: testCard,
      imageUrl: null,
      top: 20,
      left: 20,
    });
    fixture.componentInstance.store.hoverList.set({
      title: 'Hover',
      items: ['Black Lotus'],
      pointerY: 30,
      pointerX: 30,
    });

    fixture.componentInstance.store.closeTransientOverlays();

    expect(fixture.componentInstance.store.cardMenu()).toBeNull();
    expect(fixture.componentInstance.store.cardPreview()).toBeNull();
    expect(fixture.componentInstance.store.hoverList()).toBeNull();
  });

  it('keeps a pinned analysis tooltip open through document clicks and viewport changes', async () => {
    await setup({ id: 'deck-1' }, {
      id: 'deck-1',
      name: 'Tooltip deck',
      format: 'commander',
      folderId: null,
      cards: [deckCard('main-card', 'main', card('Black Lotus', 'Artifact'))],
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);
    const store = fixture.componentInstance.store;
    store.showHoverList({ clientX: 30, clientY: 30 }, 'Artifacts', ['Black Lotus']);
    store.pinHoverList(Symbol('tooltip'));

    document.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    window.dispatchEvent(new Event('resize'));

    expect(store.hoverList()?.items).toEqual(['Black Lotus']);
    store.hideHoverList();
    fixture.destroy();
  });

  it('closes transient overlays when a zoom shortcut is used', async () => {
    const testCard = card('Black Lotus', 'Artifact');
    await setup({ id: 'deck-1' }, {
      id: 'deck-1',
      name: 'Zoom deck',
      format: 'commander',
      folderId: null,
      cards: [deckCard('main-card', 'main', testCard)],
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);

    fixture.componentInstance.store.cardMenu.set({
      entryId: 'main-card',
      top: 10,
      left: 10,
      amount: 1,
      showImagePreview: true,
    });
    fixture.componentInstance.store.cardPreview.set({
      card: testCard,
      imageUrl: null,
      top: 20,
      left: 20,
    });

    fixture.componentInstance.handleDocumentKeydown(new KeyboardEvent('keydown', {
      code: 'NumpadAdd',
      ctrlKey: true,
    }));

    expect(fixture.componentInstance.store.cardMenu()).toBeNull();
    expect(fixture.componentInstance.store.cardPreview()).toBeNull();
  });

  it('closes transient overlays on desktop scroll', async () => {
    const testCard = card('Black Lotus', 'Artifact');
    await setup({ id: 'deck-1' }, {
      id: 'deck-1',
      name: 'Scroll deck',
      format: 'commander',
      folderId: null,
      cards: [deckCard('main-card', 'main', testCard)],
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);

    fixture.componentInstance.store.cardMenu.set({
      entryId: 'main-card',
      top: 10,
      left: 10,
      amount: 1,
      showImagePreview: true,
    });
    fixture.componentInstance.store.cardPreview.set({
      card: testCard,
      imageUrl: null,
      top: 20,
      left: 20,
    });

    fixture.componentInstance.handleWindowScroll();

    expect(fixture.componentInstance.store.cardMenu()).toBeNull();
    expect(fixture.componentInstance.store.cardPreview()).toBeNull();
  });

  it('publishes the deck title and shows validation in the editor', async () => {
    const deck: Deck = {
      id: 'deck-1',
      name: 'Header deck',
      format: 'commander',
      folderId: null,
      likes: 5,
      copies: 2,
      cards: [deckCard('main-card', 'main', card('Black Lotus', 'Artifact'))],
    };
    await setup({ id: 'deck-1' }, deck);
    const fixture = TestBed.createComponent(DeckEditorComponent);
    fixture.detectChanges();
    await fixture.componentInstance.store.load();

    fixture.componentInstance.store.validation.set({
      valid: false,
      format: 'commander',
      counts: { total: 100, commander: 1, main: 99, sideboard: 0, maybeboard: 0 },
      commander: { mode: 'single', names: ['Atraxa'], colorIdentity: ['W', 'U', 'B', 'G'] },
      errors: [{
        code: 'card.commander_banned',
        title: 'Banned card',
        detail: 'Black Lotus is banned in Commander.',
        cards: ['Black Lotus'],
      }],
      warnings: [],
    });
    fixture.detectChanges();

    const header = TestBed.inject(PageHeaderStore).state();
    expect(header?.title).toBe('Header deck');
    expect(header?.actions?.[0]?.id).toBe('back-to-decks');
    expect(header?.deckMetrics).toEqual({ likes: 5, copies: 2 });
    expect(header?.titleWarning?.icon).toBe('triangle-alert');
    expect(header?.titleWarning?.tooltip).toBeUndefined();
    expect(fixture.nativeElement.querySelector('app-deck-validation-report')?.textContent).toContain('Black Lotus');
  });

  it('shows only preferred-language print versions when they exist', async () => {
    const deck = buildDeckWithSingleCard({
      cards: [deckCard('main-card', 'main', printCard('sol-ring-es-1', 'es', 'one', '1'))],
    });
    await setup({ id: 'deck-1' }, deck, { cardLanguage: 'es', appLanguage: 'es' });
    const fixture = TestBed.createComponent(DeckEditorComponent);
    const { store } = fixture.componentInstance;

    store.printVersionEntry.set(deck.cards?.[0] ?? null);
    store.printVersionModalOpen.set(true);
    store.printVersionOptions.set([
      printCard('sol-ring-es-1', 'es', 'one', '1'),
      printCard('sol-ring-ph-1', 'ph', 'four', '4'),
      printCard('sol-ring-en-1', 'en', 'two', '2'),
      printCard('sol-ring-es-2', 'es', 'five', '5'),
      printCard('sol-ring-pt-1', 'pt', 'three', '3'),
      printCard('sol-ring-en-2', 'en', 'six', '6'),
    ]);

    const groups = store.printVersionGroups();

    expect(store.visiblePrintVersionOptions().map((card) => card.scryfallId)).toEqual(['sol-ring-es-1', 'sol-ring-es-2']);
    expect(groups.map((group) => group.title)).toEqual(['Español']);
    expect(groups[0]?.cards.map((card) => card.scryfallId)).toEqual(['sol-ring-es-1', 'sol-ring-es-2']);
    expect(groups.flatMap((group) => group.cards.map((card) => card.scryfallId))).not.toContain('sol-ring-pt-1');
    expect(groups.flatMap((group) => group.cards.map((card) => card.scryfallId))).not.toContain('sol-ring-en-1');
    expect(groups.flatMap((group) => group.cards.map((card) => card.scryfallId))).not.toContain('sol-ring-ph-1');
  });

  it('shows only English print versions when preferred language is English', async () => {
    const deck = buildDeckWithSingleCard({
      cards: [deckCard('main-card', 'main', printCard('sol-ring-en-1', 'en', 'one', '1'))],
    });
    await setup({ id: 'deck-1' }, deck, { cardLanguage: 'en', appLanguage: 'en' });
    const fixture = TestBed.createComponent(DeckEditorComponent);
    const { store } = fixture.componentInstance;

    await store.load();
    store.printVersionEntry.set(deck.cards?.[0] ?? null);
    store.printVersionModalOpen.set(true);
    store.printVersionOptions.set([
      printCard('sol-ring-en-1', 'en', 'one', '1'),
      printCard('sol-ring-ph-1', 'ph', 'two', '2'),
      printCard('sol-ring-fr-1', 'fr', 'three', '3'),
      printCard('sol-ring-en-2', 'en', 'four', '4'),
    ]);

    const groups = store.printVersionGroups();

    expect(store.visiblePrintVersionOptions().map((card) => card.scryfallId)).toEqual(['sol-ring-en-1', 'sol-ring-en-2']);
    expect(groups.map((group) => group.title)).toEqual(['English']);
    expect(groups[0]?.cards.map((card) => card.scryfallId)).toEqual(['sol-ring-en-1', 'sol-ring-en-2']);
    expect(groups.flatMap((group) => group.cards.map((card) => card.scryfallId))).not.toContain('sol-ring-fr-1');
    expect(groups.flatMap((group) => group.cards.map((card) => card.scryfallId))).not.toContain('sol-ring-ph-1');

    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.print-version-name')).toBeNull();
    expect(fixture.nativeElement.querySelector('.print-version-intro strong')?.textContent?.trim())
      .toBe(deck.cards?.[0]?.card.name);
    expect(fixture.nativeElement.querySelector('.modal-panel')?.classList.contains('modal-panel-wide')).toBe(true);
    expect(fixture.nativeElement.querySelectorAll('.print-version-card small').length).toBe(2);
  });

  it('does not revalidate when selecting an equivalent print version', async () => {
    const deck = buildDeckWithSingleCard();
    const nextPrint = {
      ...card('Sol Ring', 'Artifact'),
      id: 'sol-ring-alt-id',
      scryfallId: 'sol-ring-alt-scryfall-id',
      set: 'alt',
      collectorNumber: '2',
    };
    const updatedDeck: Deck = {
      ...deck,
      cards: [deckCard('main-card', 'main', nextPrint)],
    };
    const { decksApi } = await setup({ id: 'deck-1' }, deck);
    decksApi.selectPrinting.mockReturnValue(of({ deck: updatedDeck }));
    const fixture = TestBed.createComponent(DeckEditorComponent);
    fixture.detectChanges();
    await fixture.componentInstance.store.load();
    await fixture.whenStable();

    decksApi.validateCommander.mockClear();
    const { store } = fixture.componentInstance;
    store.printVersionEntry.set(deck.cards?.[0] ?? null);
    store.printVersionModalOpen.set(true);

    expect(store.canSavePrintVersion()).toBe(false);
    store.selectPrintVersion(nextPrint);
    expect(decksApi.selectPrinting).not.toHaveBeenCalled();
    expect(store.canSavePrintVersion()).toBe(true);
    store.selectPrintVersion(store.printVersionEntry()!.card);
    expect(store.canSavePrintVersion()).toBe(false);
    store.selectPrintVersion(nextPrint);
    await store.savePrintVersion();

    expect(decksApi.selectPrinting).toHaveBeenCalledWith('deck-1', 'main-card', 'sol-ring-alt-scryfall-id', expect.objectContaining({ activeVersionId: 'version-1' }));
    expect(decksApi.validateCommander).not.toHaveBeenCalled();
    expect(store.printVersionModalOpen()).toBe(true);
    expect(store.isCurrentPrintVersion(nextPrint)).toBe(true);
    store.selectPrintVersion(nextPrint);
    await store.savePrintVersion();
    expect(decksApi.selectPrinting).toHaveBeenCalledTimes(1);
  });

  it('keeps the merged deck entry selected when changing a printing', async () => {
    const deck = buildDeckWithSingleCard();
    const nextPrint = { ...card('Sol Ring', 'Artifact'), scryfallId: 'other-print' };
    const mergedEntry = deckCard('merged-card', 'main', nextPrint, 2);
    const { decksApi } = await setup({ id: 'deck-1' }, deck);
    decksApi.selectPrinting.mockReturnValue(of({ deck: { ...deck, cards: [mergedEntry] } }));
    const fixture = TestBed.createComponent(DeckEditorComponent);
    const { store } = fixture.componentInstance;
    await store.load();
    store.printVersionEntry.set(deck.cards?.[0] ?? null);
    store.printVersionModalOpen.set(true);

    store.selectPrintVersion(nextPrint);
    await store.savePrintVersion();

    expect(store.printVersionEntry()).toEqual(mergedEntry);
    expect(store.printVersionModalOpen()).toBe(true);
  });

  it('keeps the current printing selected when the update fails', async () => {
    const deck = buildDeckWithSingleCard();
    const { decksApi } = await setup({ id: 'deck-1' }, deck);
    decksApi.selectPrinting.mockReturnValue(throwError(() => new Error('Update failed')));
    const fixture = TestBed.createComponent(DeckEditorComponent);
    const { store } = fixture.componentInstance;
    await store.load();
    store.printVersionEntry.set(deck.cards?.[0] ?? null);
    store.printVersionModalOpen.set(true);

    store.selectPrintVersion({ ...card('Sol Ring', 'Artifact'), scryfallId: 'other-print' });
    await store.savePrintVersion();

    expect(store.printVersionEntry()).toEqual(deck.cards?.[0]);
    expect(store.printVersionModalOpen()).toBe(true);
    expect(store.printVersionSelectionError()).toBe('Update failed');
    expect(store.canSavePrintVersion()).toBe(true);
  });

  it('returns only non-empty print version sections', async () => {
    const deck = buildDeckWithSingleCard({
      cards: [deckCard('main-card', 'main', printCard('sol-ring-en-1', 'en', 'one', '1'))],
    });
    await setup({ id: 'deck-1' }, deck, { cardLanguage: 'es', appLanguage: 'es' });
    const fixture = TestBed.createComponent(DeckEditorComponent);
    const { store } = fixture.componentInstance;

    store.printVersionEntry.set(deck.cards?.[0] ?? null);
    store.printVersionModalOpen.set(true);
    store.printVersionOptions.set([
      printCard('sol-ring-en-1', 'en', 'one', '1'),
      printCard('sol-ring-en-2', 'en', 'two', '2'),
    ]);

    expect(store.printVersionGroups().map((group) => group.title)).toEqual(['Inglés']);
  });

  it('does not render selectable print-version cards when the effective language has one version', async () => {
    const deck = buildDeckWithSingleCard({
      cards: [deckCard('main-card', 'main', printCard('sol-ring-es-1', 'es', 'one', '1'))],
    });
    await setup({ id: 'deck-1' }, deck, { cardLanguage: 'es', appLanguage: 'es' });
    const fixture = TestBed.createComponent(DeckEditorComponent);
    const { store } = fixture.componentInstance;

    await store.load();
    store.printVersionEntry.set(deck.cards?.[0] ?? null);
    store.printVersionModalOpen.set(true);
    store.printVersionOptions.set([
      printCard('sol-ring-es-1', 'es', 'one', '1'),
      printCard('sol-ring-en-1', 'en', 'two', '2'),
      printCard('sol-ring-en-2', 'en', 'three', '3'),
    ]);
    fixture.detectChanges();

    expect(store.visiblePrintVersionOptions().map((card) => card.scryfallId)).toEqual(['sol-ring-es-1']);
    expect(fixture.nativeElement.querySelector('.print-version-intro')).toBeNull();
    expect(fixture.nativeElement.querySelector('.modal-title-row')).toBeNull();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')?.getAttribute('aria-label')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('.print-version-card')).toBeNull();
    expect(fixture.nativeElement.querySelector('.print-version-modal .ok-notice')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')?.classList.contains('modal-panel-compact')).toBe(true);
  });

  it('shows the deck printing even when it is outside the preferred language', async () => {
    const current = printCard('original-en', 'en', 'one', '1');
    const alternative = printCard('alternative-es', 'es', 'two', '2');
    const deck = buildDeckWithSingleCard({ cards: [deckCard('main-card', 'main', current)] });
    const { decksApi } = await setup({ id: 'deck-1' }, deck, { cardLanguage: 'es', appLanguage: 'es' });
    decksApi.selectPrinting.mockReturnValue(of({
      deck: { ...deck, cards: [deckCard('main-card', 'main', alternative)] },
    }));
    const fixture = TestBed.createComponent(DeckEditorComponent);
    const { store } = fixture.componentInstance;
    await store.load();
    store.printVersionEntry.set(deck.cards?.[0] ?? null);
    store.printVersionInitialCard.set(current);
    store.printVersionModalOpen.set(true);
    store.printVersionOptions.set([alternative]);
    fixture.detectChanges();

    expect(store.visiblePrintVersionOptions().map((card) => card.scryfallId))
      .toEqual(['original-en', 'alternative-es']);
    expect(store.printVersionGroups().map((group) => group.title)).toEqual(['Inglés', 'Español']);
    expect(fixture.nativeElement.querySelector('.print-version-card.current .print-version-selected-mark')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('.print-version-current')).not.toBeNull();
    const originalCard = fixture.nativeElement.querySelector('.print-version-card.current');

    store.selectPrintVersion(alternative);
    expect(store.isSelectedPrintVersion(alternative)).toBe(true);
    expect(store.isCurrentPrintVersion(current)).toBe(true);
    await store.savePrintVersion();
    fixture.detectChanges();

    expect(store.visiblePrintVersionOptions().map((card) => card.scryfallId))
      .toEqual(['original-en', 'alternative-es']);
    expect(fixture.nativeElement.querySelector('.print-version-card')).toBe(originalCard);
    expect(store.isCurrentPrintVersion(alternative)).toBe(true);
  });

  it('uses a reduced limit when searching missing cards in the deck editor', async () => {
    await setup({ id: 'deck-1' }, buildDeckWithSingleCard());
    const fixture = TestBed.createComponent(DeckEditorComponent);
    const cardsApi = TestBed.inject(CardsApi) as unknown as { search: ReturnType<typeof vi.fn> };

    fixture.componentInstance.store.missingSearchQuery = 'Sol Ring';
    await fixture.componentInstance.store.searchMissingQuery();

    expect(cardsApi.search).toHaveBeenCalledWith('Sol Ring', 1, 60);
  });

  it('passes commander color identity to the deckbuilder autocomplete search filters', async () => {
    await setup({ id: 'deck-1' }, {
      id: 'deck-1',
      name: 'Talrand',
      format: 'commander',
      folderId: null,
      cards: [
        deckCard('commander-card', 'commander', card('Talrand, Sky Summoner', 'Legendary Creature', 'normal', ['U'])),
        deckCard('main-card', 'main', card('Sol Ring', 'Artifact')),
      ],
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();
    fixture.detectChanges();

    const autocomplete = fixture.debugElement.query(By.directive(CardAutocompleteComponent)).componentInstance as CardAutocompleteComponent;

    expect(autocomplete.filters).toEqual({ colorIdentity: ['U'] });
  });

  it('leaves deckbuilder autocomplete search unfiltered when there is no commander color identity', async () => {
    await setup({ id: 'deck-1' }, {
      id: 'deck-1',
      name: 'No commander yet',
      format: 'commander',
      folderId: null,
      cards: [deckCard('main-card', 'main', card('Sol Ring', 'Artifact'))],
    });
    const fixture = TestBed.createComponent(DeckEditorComponent);

    await fixture.componentInstance.store.load();
    fixture.detectChanges();

    const autocomplete = fixture.debugElement.query(By.directive(CardAutocompleteComponent)).componentInstance as CardAutocompleteComponent;

    expect(autocomplete.filters).toEqual({});
  });

  it('renders battle hover previews with the rotated cards treatment', async () => {
    await setup({ id: 'deck-1' }, buildDeckWithSingleCard());
    const fixture = TestBed.createComponent(DeckEditorComponent);
    const battleCard = {
      ...card('Invasion of Zendikar', 'Battle - Siege'),
      imageUris: { normal: 'https://cards.test/invasion-of-zendikar.jpg' },
    };

    fixture.componentInstance.store.deck.set(buildDeckWithSingleCard());
    fixture.componentInstance.store.loading.set(false);
    fixture.componentInstance.store.cardPreview.set({
      card: battleCard,
      imageUrl: 'https://cards.test/invasion-of-zendikar.jpg',
      top: 24,
      left: 32,
    });
    fixture.detectChanges();

    const previewImage = fixture.nativeElement.querySelector('.card-hover-preview img') as HTMLImageElement | null;

    expect(previewImage).not.toBeNull();
    expect(previewImage?.classList.contains('card-image--battle')).toBe(true);
  });

  it('removes the battle hover rotation when the flipped visible face is not a battle', async () => {
    await setup({ id: 'deck-1' }, buildDeckWithSingleCard());
    const fixture = TestBed.createComponent(DeckEditorComponent);
    const doubleFacedBattle = {
      ...card('Invasion of Zendikar // Awakened Skyclave', 'Battle - Siege', 'transform'),
      imageUris: { normal: 'https://cards.test/invasion-of-zendikar.jpg' },
      cardFaces: [
        cardFace('Invasion of Zendikar', 'https://cards.test/invasion-of-zendikar.jpg', 'Battle - Siege'),
        cardFace('Awakened Skyclave', 'https://cards.test/awakened-skyclave.jpg', 'Land'),
      ],
    };

    fixture.componentInstance.store.deck.set({
      ...buildDeckWithSingleCard(),
      cards: [deckCard('main-card', 'main', doubleFacedBattle)],
    });
    fixture.componentInstance.store.loading.set(false);
    fixture.componentInstance.store.cardPreview.set({
      card: doubleFacedBattle,
      imageUrl: 'https://cards.test/awakened-skyclave.jpg',
      top: 24,
      left: 32,
    });
    fixture.componentInstance.store.toggleCardFace(new MouseEvent('click'), doubleFacedBattle, { updatePreview: false });
    fixture.detectChanges();

    const previewRoot = fixture.nativeElement.querySelector('.card-hover-preview') as HTMLElement | null;
    const previewImage = fixture.nativeElement.querySelector('.card-hover-preview img') as HTMLImageElement | null;

    expect(previewRoot?.classList.contains('card-hover-preview--battle')).toBe(false);
    expect(previewImage?.classList.contains('card-image--battle')).toBe(false);
  });
});

function deckCard(id: string, section: DeckSection, card: Card, quantity = 1): DeckCard {
  return { id, section, card, quantity };
}

function manyDeckCards(prefix: string, count: number, typeLine: string): DeckCard[] {
  return Array.from({ length: count }, (_, index) => {
    const name = `${prefix} ${index + 1}`;

    return deckCard(`${prefix}-${index + 1}`, 'main', card(name, typeLine));
  });
}

function estimatedGroupWeight(id: string, quantity: number): number {
  return id === 'commander' ? 10 : 2 + quantity;
}

function buildDeckWithSingleCard(overrides: Partial<Deck> = {}): Deck {
  return {
    id: 'deck-1',
    activeVersionId: 'version-1',
    name: 'Print deck',
    format: 'commander',
    folderId: null,
    cards: [deckCard('main-card', 'main', card('Sol Ring', 'Artifact'))],
    ...overrides,
  };
}

function validCommanderValidation() {
  return {
    valid: true,
    format: 'commander' as const,
    counts: { total: 100, commander: 1, main: 99, sideboard: 0, maybeboard: 0 },
    commander: { mode: 'single' as const, names: ['Atraxa'], colorIdentity: ['W', 'U', 'B', 'G'] },
    errors: [],
    warnings: [],
  };
}

function editorTokenSnapshot() {
  return {
    hit: false,
    reason: 'missing',
    calculatedAt: '2026-07-10T10:00:00+00:00',
    deckHash: 'deck-hash',
    cardLanguage: 'en',
    payloadVersion: 'deck_editor_tokens_v2',
    tokenDataVersion: 'token-data-version',
  };
}

function buildBracketEstimate(bracket: 1 | 2 | 3 | 4 | 5, label: 'Exhibition' | 'Core' | 'Upgraded' | 'Optimized' | 'cEDH') {
  return {
    bracket,
    label,
    confidence: 'medium',
    method: 'commander_brackets_beta_v1',
    floor: bracket,
    ceiling: bracket,
    ruleBreakers: [],
    differences: {
      themeScore: 0,
      staplesScore: 0,
      speedScore: 0,
      metagameScore: 0,
      manaEfficiencyScore: 0,
    },
    officialSignals: {
      gameChangers: { count: 0, status: 'none', cards: [] },
      massLandDenial: { detected: false, count: 0, cards: [] },
      extraTurns: { count: 0, chainsOrLoops: false, cards: [] },
      twoCardCombos: { count: 0, beforeTurnSix: false, lateGameOnly: false },
      nonLandTutors: { count: 0, efficientCount: 0, cards: [] },
    },
    reasonCodes: [],
    reasons: [],
    warnings: [],
    explanation: {
      short: '',
      long: '',
      officialCriteria: [],
      detectedSignalsExplanation: [],
      ruleBreakersExplanation: [],
      differenceModel: {
        theme: '',
        staples: '',
        speed: '',
        metagame: '',
        manaEfficiency: '',
      },
      reasonCodes: [],
    },
  };
}

function card(name: string, typeLine: string, layout = 'normal', colorIdentity: Array<'W' | 'U' | 'B' | 'R' | 'G'> = []): Card {
  return {
    id: `${name}-id`,
    scryfallId: `${name}-scryfall-id`,
    name,
    manaCost: null,
    typeLine,
    oracleText: null,
    colors: [],
    colorIdentity,
    legalities: {},
    imageUris: {},
    layout,
    commanderLegal: true,
    set: null,
    collectorNumber: null,
  };
}

function cardFace(name: string, imageUri: string | null = `/cards/${name}.jpg`, typeLine: string | null = null): CardFace {
  return {
    name,
    manaCost: null,
    typeLine,
    oracleText: null,
    power: null,
    toughness: null,
    loyalty: null,
    colors: [],
    imageUris: imageUri ? { normal: imageUri } : {},
  };
}

function printCard(scryfallId: string, lang: string, setCode: string, collectorNumber: string): Card {
  return {
    ...card('Sol Ring', 'Artifact'),
    id: scryfallId,
    scryfallId,
    lang,
    set: setCode,
    collectorNumber,
  };
}

function languageNamesForLocale(locale: 'en' | 'es'): Record<SupportedLanguageCode, string> {
  return locale === 'es'
    ? {
      en: 'Inglés',
      fr: 'Francés',
      de: 'Alemán',
      it: 'Italiano',
      es: 'Español',
      ja: 'Japonés',
      zhs: 'Chino simplificado',
      pt: 'Portugués',
      ru: 'Ruso',
      nl: 'Neerlandés',
      ca: 'Catalán',
    }
    : {
      en: 'English',
      fr: 'French',
      de: 'German',
      it: 'Italian',
      es: 'Spanish',
      ja: 'Japanese',
      zhs: 'Chinese (Simplified)',
      pt: 'Portuguese',
      ru: 'Russian',
      nl: 'Dutch',
      ca: 'Catalan',
    };
}
