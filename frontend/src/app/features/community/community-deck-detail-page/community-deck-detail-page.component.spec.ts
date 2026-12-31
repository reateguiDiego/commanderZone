import { HttpErrorResponse } from '@angular/common/http';
import { importProvidersFrom, signal } from '@angular/core';
import { convertToParamMap } from '@angular/router';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, Router, provideRouter } from '@angular/router';
import { ArrowLeft, Ban, BarChart3, Bell, Biohazard, BookmarkPlus, Bug, Building2, Camera, Check, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Circle, CircleHelp, CircleQuestionMark, CircleUserRound, Copy, Crown, Dices, DoorOpen, EllipsisVertical, Eye, EyeOff, FileDown, FileUp, Flag, FlaskConical, Folder, FolderPlus, Ghost, Gift, Globe, Hammer, Heart, HeartHandshake, History, Image, Info, KeyRound, Layers3, LayoutGrid, Library, Link, Link2Off, List, LoaderCircle, Lock, LogIn, LogOut, LucideAngularModule, MapPin, Maximize2, Menu, MessageCircle, MessageSquare, Minus, MoonStar, MoreVertical, MoveDown, MoveUp, Palette, Pencil, Play, Plus, Radiation, RefreshCcw, Repeat, RotateCcw, RotateCw, Save, ScrollText, Search, SearchX, Send, Settings, ShieldAlert, ShieldCheck, Shuffle, Skull, SlidersHorizontal, Sparkles, Square, Sun, Swords, TabletSmartphone, Tickets, Trash, Trash2, TriangleAlert, Trophy, Unlink2, Upload, UserPlus, UserRoundX, Users, Vote, X, Zap } from 'lucide-angular';
import { Subject, of, throwError } from 'rxjs';
import { CardsApi } from '../../../core/api/cards.api';
import { AuthStore } from '../../../core/auth/auth.store';
import { CommunityApi } from '../../../core/api/community.api';
import { DeckFormatsApi } from '../../../core/api/deck-formats.api';
import { DeckBracketEstimate } from '../../../core/models/deck-analysis.model';
import { CommunityDeckDetail } from '../../../core/models/community.model';
import { LanguagePreferencesService } from '../../../core/localization/language-preferences.service';
import { PageHeaderStore } from '../../../core/ui/page-header.store';
import { CommunityDeckDetailPageComponent } from './community-deck-detail-page.component';

describe('CommunityDeckDetailPageComponent', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('renders a readonly community deck detail without edit actions', async () => {
    vi.stubGlobal('matchMedia', vi.fn().mockImplementation(() => ({
      matches: false,
      media: '',
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })));

    const communityApi = {
      copyDeck: vi.fn().mockReturnValue(of({
        deck: { id: 'saved-deck', name: 'Readonly Deck', format: 'commander', folderId: null, cards: [] },
        source: { id: 'deck-1', copies: 1 },
      })),
      likeDeck: vi.fn().mockReturnValue(of({ deck: { id: 'deck-1', likes: 1, likedByViewer: true } })),
      getCommunityDeckBracketAnalysis: vi.fn().mockReturnValue(of({ bracket: bracketFixture() })),
      deck: vi.fn().mockReturnValue(of({
        deck: {
          id: 'deck-1',
          name: 'Readonly Deck',
          format: 'commander',
          valid: true,
          cropImage: null,
          commanderName: 'Atraxa, Grand Unifier',
          colorIdentity: ['W', 'U', 'B', 'G'],
          updatedAt: '2026-06-26T00:00:00Z',
          likes: 0,
          copies: 0,
          creatorUserId: 'user-1',
          likedByViewer: false,
          visibility: 'public',
          publicSlug: 'readonly-deck-a7f3c9d2',
          folderId: null,
          commanders: [{
            id: 'card-1',
            scryfallId: 'card-1',
            name: 'Atraxa, Grand Unifier',
            manaCost: '{G}{W}{U}{B}',
            typeLine: 'Legendary Creature',
            oracleText: null,
            colors: ['G', 'W', 'U', 'B'],
            colorIdentity: ['G', 'W', 'U', 'B'],
            legalities: { commander: 'legal' },
            imageUris: {},
            layout: 'normal',
            commanderLegal: true,
            set: null,
            collectorNumber: null,
          }],
          cards: [{
            id: 'deck-card-1',
            quantity: 1,
            section: 'commander',
            card: {
              id: 'card-1',
              scryfallId: 'card-1',
              name: 'Atraxa, Grand Unifier',
              manaCost: '{G}{W}{U}{B}',
              typeLine: 'Legendary Creature',
              oracleText: null,
              colors: ['G', 'W', 'U', 'B'],
              colorIdentity: ['G', 'W', 'U', 'B'],
              legalities: { commander: 'legal' },
              imageUris: {},
              layout: 'normal',
              commanderLegal: true,
              set: null,
              collectorNumber: null,
            },
          }],
          sections: {
            commander: [],
            main: [],
            sideboard: [],
            maybeboard: [],
          },
          owner: {
            id: 'owner-1',
            displayName: 'Alber',
            displayNameStyle: { type: 'preset', presetId: 'obsidian-crown', textColor: '#ffeeaa' },
          },
        },
      })),
    };

    await TestBed.configureTestingModule({
      imports: [CommunityDeckDetailPageComponent],
      providers: [
        provideRouter([]),
        importProvidersFrom(LucideAngularModule.pick({ ArrowLeft, Ban, BarChart3, Bell, Biohazard, BookmarkPlus, Bug, Building2, Camera, Check, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Circle, CircleHelp, CircleQuestionMark, CircleUserRound, Copy, Crown, Dices, DoorOpen, EllipsisVertical, Eye, EyeOff, FileDown, FileUp, Flag, FlaskConical, Folder, FolderPlus, Ghost, Gift, Globe, Hammer, Heart, HeartHandshake, History, Image, Info, KeyRound, Layers3, LayoutGrid, Library, Link, Link2Off, List, LoaderCircle, Lock, LogIn, LogOut, MapPin, Maximize2, Menu, MessageCircle, MessageSquare, Minus, MoonStar, MoreVertical, MoveDown, MoveUp, Palette, Pencil, Play, Plus, Radiation, RefreshCcw, Repeat, RotateCcw, RotateCw, Save, ScrollText, Search, SearchX, Send, Settings, ShieldAlert, ShieldCheck, Shuffle, Skull, SlidersHorizontal, Sparkles, Square, Sun, Swords, TabletSmartphone, Tickets, Trash, Trash2, TriangleAlert, Trophy, Unlink2, Upload, UserPlus, UserRoundX, Users, Vote, X, Zap })),
        {
          provide: CommunityApi,
          useValue: communityApi,
        },
        { provide: AuthStore, useValue: { isAuthenticated: signal(false), user: signal(null) } },
        {
          provide: CardsApi,
          useValue: {
            get: vi.fn().mockReturnValue(of({
              card: {
                id: 'card-1',
                scryfallId: 'card-1',
                name: 'Atraxa, Grand Unifier',
                manaCost: '{G}{W}{U}{B}',
                typeLine: 'Legendary Creature',
                oracleText: 'Flying, vigilance, deathtouch, lifelink',
                colors: ['G', 'W', 'U', 'B'],
                colorIdentity: ['G', 'W', 'U', 'B'],
                legalities: { commander: 'legal' },
                imageUris: {},
                layout: 'normal',
                commanderLegal: true,
                set: 'one',
                collectorNumber: '196',
              },
            })),
            printings: vi.fn().mockReturnValue(of({ data: [] })),
          },
        },
        {
          provide: DeckFormatsApi,
          useValue: {
            list: vi.fn().mockReturnValue(of({ data: [] })),
          },
        },
        { provide: LanguagePreferencesService, useValue: { cardLanguage: () => 'es' } },
        {
          provide: ActivatedRoute,
          useValue: { snapshot: { paramMap: convertToParamMap({ id: 'deck-1' }) } },
        },
      ],
    }).compileComponents();

    const router = TestBed.inject(Router);
    const navigateSpy = vi.spyOn(router, 'navigate').mockResolvedValue(true);
    const fixture = TestBed.createComponent(CommunityDeckDetailPageComponent);
    fixture.detectChanges();
    await vi.waitFor(() => expect(fixture.componentInstance.loading()).toBe(false));
    fixture.detectChanges();

    const header = TestBed.inject(PageHeaderStore).state();
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Advanced Analysis');
    expect(text).toContain('Analysis');
    const sectionTabs = fixture.nativeElement.querySelector('app-community-deck-inspector app-tab-list')?.textContent ?? '';
    expect(sectionTabs).toContain('Analysis');
    expect(sectionTabs).not.toContain('Validation');
    expect(sectionTabs).not.toContain('Maybeboard');
    expect(text).not.toContain('History');
    expect(text).not.toContain('Missing');
    expect(header?.title).toBe('Readonly Deck');
    expect(header?.context).toBe('community-deck-detail');
    expect(header?.sharedBy?.displayName).toBe('Alber');
    await vi.waitFor(() => expect(communityApi.getCommunityDeckBracketAnalysis).toHaveBeenCalledWith('readonly-deck-a7f3c9d2'));
    await vi.waitFor(() => expect(fixture.componentInstance.bracket()?.bracket).toBe(3));
    fixture.detectChanges();
    expect(TestBed.inject(PageHeaderStore).state()?.bracket?.bracket).toBe(3);
    expect(TestBed.inject(PageHeaderStore).state()?.bracket).toBeDefined();
    expect(header?.sharedBy?.nameStyle).toEqual({ type: 'preset', presetId: 'obsidian-crown', textColor: '#ffeeaa' });
    expect(header?.stats).toBeUndefined();
    expect(header?.actions?.map((action) => action.id)).toEqual([
      'back-to-community-decks',
      'like-deck',
      'save-deck',
      'export-deck',
      'share-deck',
    ]);
    const likeAction = header?.actions?.find((action) => action.id === 'like-deck');
    expect(likeAction?.tone).toBe('danger');
    expect(header?.deckMetrics?.likes).toBe(0);
    expect(likeAction?.variant).toBe('secondary');
    expect(header?.deckMetrics?.copies).toBe(0);
    const advancedAnalysisLink = fixture.nativeElement.querySelector(
      'a[aria-label="Open advanced analysis for this community deck"]',
    ) as HTMLAnchorElement | null;
    expect(advancedAnalysisLink?.getAttribute('href')).toBe('/community/decks/readonly-deck-a7f3c9d2/analysis');
    const navigateByUrlSpy = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);
    advancedAnalysisLink?.click();
    expect(router.serializeUrl(navigateByUrlSpy.mock.calls[0]?.[0] as Parameters<Router['serializeUrl']>[0]))
      .toBe('/community/decks/readonly-deck-a7f3c9d2/analysis');
    expect(fixture.nativeElement.querySelector('app-deck-card-menu')).toBeNull();

    const saveAction = header?.actions?.find((action) => action.id === 'save-deck');
    expect(saveAction).toBeDefined();
    saveAction?.execute();
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Do you want to save this deck to your deck list?');
    expect(communityApi.copyDeck).not.toHaveBeenCalled();

    const confirmButton = fixture.nativeElement.querySelector('app-modal .modal-panel button.primary-button') as HTMLButtonElement;
    confirmButton.click();
    await vi.waitFor(() => expect(navigateSpy).toHaveBeenCalledWith(['/auth/register']));
    expect(communityApi.copyDeck).not.toHaveBeenCalled();
  });

  it('opens the shared details modal for community deck card actions', async () => {
    vi.stubGlobal('matchMedia', vi.fn().mockImplementation(() => ({
      matches: false,
      media: '',
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })));

    const cardsApi = {
      get: vi.fn().mockReturnValue(of({
        card: {
          id: 'card-1',
          scryfallId: 'card-1',
          name: 'Atraxa, Grand Unifier',
          manaCost: '{G}{W}{U}{B}',
          typeLine: 'Legendary Creature',
          oracleText: 'Flying, vigilance, deathtouch, lifelink',
          colors: ['G', 'W', 'U', 'B'],
          colorIdentity: ['G', 'W', 'U', 'B'],
          legalities: { commander: 'legal' },
          imageUris: {},
          layout: 'normal',
          commanderLegal: true,
          set: 'one',
          collectorNumber: '196',
        },
      })),
      printings: vi.fn().mockReturnValue(of({ data: [] })),
      strategy: vi.fn().mockReturnValue(of({ strategy: { gameChanger: false, signals: [] } })),
    };

    await TestBed.configureTestingModule({
      imports: [CommunityDeckDetailPageComponent],
      providers: [
        provideRouter([]),
        importProvidersFrom(LucideAngularModule.pick({ ArrowLeft, Ban, BarChart3, Bell, Biohazard, BookmarkPlus, Bug, Building2, Camera, Check, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Circle, CircleHelp, CircleQuestionMark, CircleUserRound, Copy, Crown, Dices, DoorOpen, EllipsisVertical, Eye, EyeOff, FileDown, FileUp, Flag, FlaskConical, Folder, FolderPlus, Ghost, Gift, Globe, Hammer, Heart, HeartHandshake, History, Image, Info, KeyRound, Layers3, LayoutGrid, Library, Link, Link2Off, List, LoaderCircle, Lock, LogIn, LogOut, MapPin, Maximize2, Menu, MessageCircle, MessageSquare, Minus, MoonStar, MoreVertical, MoveDown, MoveUp, Palette, Pencil, Play, Plus, Radiation, RefreshCcw, Repeat, RotateCcw, RotateCw, Save, ScrollText, Search, SearchX, Send, Settings, ShieldAlert, ShieldCheck, Shuffle, Skull, SlidersHorizontal, Sparkles, Square, Sun, Swords, TabletSmartphone, Tickets, Trash, Trash2, TriangleAlert, Trophy, Unlink2, Upload, UserPlus, UserRoundX, Users, Vote, X, Zap })),
        {
          provide: CommunityApi,
          useValue: {
            deck: vi.fn().mockReturnValue(of({
              deck: {
                id: 'deck-1',
                name: 'Readonly Deck',
                format: 'commander',
                valid: true,
                cropImage: null,
                commanderName: 'Atraxa, Grand Unifier',
                colorIdentity: ['W', 'U', 'B', 'G'],
                updatedAt: '2026-06-26T00:00:00Z',
                likes: 0,
                copies: 0,
                creatorUserId: 'user-1',
                likedByViewer: false,
                visibility: 'public',
                folderId: null,
                commanders: [],
                cards: [{
                  id: 'deck-card-1',
                  quantity: 1,
                  section: 'commander',
                  card: {
                    id: 'card-1',
                    scryfallId: 'card-1',
                    name: 'Atraxa, Grand Unifier',
                    manaCost: '{G}{W}{U}{B}',
                    typeLine: 'Legendary Creature',
                    oracleText: null,
                    colors: ['G', 'W', 'U', 'B'],
                    colorIdentity: ['G', 'W', 'U', 'B'],
                    legalities: { commander: 'legal' },
                    imageUris: {},
                    layout: 'normal',
                    commanderLegal: true,
                    set: 'one',
                    collectorNumber: '196',
                  },
                }],
                sections: {
                  commander: [],
                  main: [],
                  sideboard: [],
                  maybeboard: [],
                },
                owner: { id: 'owner-1', displayName: 'Alber' },
              },
            })),
            getCommunityDeckBracketAnalysis: vi.fn().mockReturnValue(of({ bracket: null })),
            copyDeck: vi.fn(),
            likeDeck: vi.fn(),
          },
        },
        { provide: CardsApi, useValue: cardsApi },
        { provide: AuthStore, useValue: { isAuthenticated: signal(true), user: signal({ id: 'current-user' }) } },
        {
          provide: DeckFormatsApi,
          useValue: {
            list: vi.fn().mockReturnValue(of({ data: [] })),
          },
        },
        { provide: LanguagePreferencesService, useValue: { cardLanguage: () => 'es' } },
        {
          provide: ActivatedRoute,
          useValue: { snapshot: { paramMap: convertToParamMap({ id: 'deck-1' }) } },
        },
      ],
    }).compileComponents();

    const fixture = TestBed.createComponent(CommunityDeckDetailPageComponent);
    fixture.detectChanges();
    await vi.waitFor(() => expect(fixture.componentInstance.loading()).toBe(false));

    await fixture.componentInstance.handleCardAction({
      action: 'details',
      card: {
        id: 'card-1',
        scryfallId: 'card-1',
        name: 'Atraxa, Grand Unifier',
        manaCost: '{G}{W}{U}{B}',
        typeLine: 'Legendary Creature',
        oracleText: null,
        colors: ['G', 'W', 'U', 'B'],
        colorIdentity: ['G', 'W', 'U', 'B'],
        legalities: { commander: 'legal' },
        imageUris: {},
        layout: 'normal',
        commanderLegal: true,
        set: 'one',
        collectorNumber: '196',
      },
    });
    fixture.detectChanges();

    expect(cardsApi.get).toHaveBeenCalledWith('card-1');
    expect(fixture.componentInstance.detailsDialog()?.card?.name).toBe('Atraxa, Grand Unifier');
    expect(fixture.nativeElement.querySelector('app-card-details-modal')).not.toBeNull();
  });

  it('keeps the page loading until the community bracket request completes', async () => {
    vi.stubGlobal('matchMedia', vi.fn().mockImplementation(() => ({
      matches: false,
      media: '',
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })));

    const bracketResponse = new Subject<{ bracket: DeckBracketEstimate }>();
    const communityApi = {
      copyDeck: vi.fn(),
      likeDeck: vi.fn(),
      getCommunityDeckBracketAnalysis: vi.fn().mockReturnValue(bracketResponse.asObservable()),
      deck: vi.fn().mockReturnValue(of({ deck: communityDeckFixture() })),
    };

    await TestBed.configureTestingModule({
      imports: [CommunityDeckDetailPageComponent],
      providers: [
        provideRouter([]),
        importProvidersFrom(LucideAngularModule.pick({ ArrowLeft, Ban, BarChart3, Bell, Biohazard, BookmarkPlus, Bug, Building2, Camera, Check, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Circle, CircleHelp, CircleQuestionMark, CircleUserRound, Copy, Crown, Dices, DoorOpen, EllipsisVertical, Eye, EyeOff, FileDown, FileUp, Flag, FlaskConical, Folder, FolderPlus, Ghost, Gift, Globe, Hammer, Heart, HeartHandshake, History, Image, Info, KeyRound, Layers3, LayoutGrid, Library, Link, Link2Off, List, LoaderCircle, Lock, LogIn, LogOut, MapPin, Maximize2, Menu, MessageCircle, MessageSquare, Minus, MoonStar, MoreVertical, MoveDown, MoveUp, Palette, Pencil, Play, Plus, Radiation, RefreshCcw, Repeat, RotateCcw, RotateCw, Save, ScrollText, Search, SearchX, Send, Settings, ShieldAlert, ShieldCheck, Shuffle, Skull, SlidersHorizontal, Sparkles, Square, Sun, Swords, TabletSmartphone, Tickets, Trash, Trash2, TriangleAlert, Trophy, Unlink2, Upload, UserPlus, UserRoundX, Users, Vote, X, Zap })),
        { provide: CommunityApi, useValue: communityApi },
        {
          provide: DeckFormatsApi,
          useValue: {
            list: vi.fn().mockReturnValue(of({
              data: [{ id: 'commander', name: 'Commander', minCards: 100, maxCards: 100, hasCommander: true }],
            })),
          },
        },
        {
          provide: CardsApi,
          useValue: {
            get: vi.fn(),
            printings: vi.fn(),
          },
        },
        { provide: AuthStore, useValue: { isAuthenticated: signal(false), user: signal(null) } },
        { provide: LanguagePreferencesService, useValue: { cardLanguage: () => 'es' } },
        {
          provide: ActivatedRoute,
          useValue: { snapshot: { paramMap: convertToParamMap({ id: 'readonly-deck-a7f3c9d2' }) } },
        },
      ],
    }).compileComponents();

    const fixture = TestBed.createComponent(CommunityDeckDetailPageComponent);
    fixture.detectChanges();

    await vi.waitFor(() => expect(fixture.componentInstance.deck()?.id).toBe('deck-1'));
    expect(fixture.componentInstance.loading()).toBe(true);
    expect(fixture.nativeElement.querySelector('app-global-loader')).not.toBeNull();

    bracketResponse.next({ bracket: bracketFixture() });
    bracketResponse.complete();

    await vi.waitFor(() => expect(fixture.componentInstance.loading()).toBe(false));
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('app-global-loader')).toBeNull();
    expect(TestBed.inject(PageHeaderStore).state()?.bracket).toBeDefined();
  });

  it.each([false, true])('copies the deck with precon=%s', async (precon) => {
    vi.stubGlobal('matchMedia', vi.fn().mockImplementation(() => ({
      matches: false,
      media: '',
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })));

    const communityApi = {
      deck: vi.fn().mockReturnValue(of({
        deck: {
          id: 'deck-1',
          sourceUrl: precon ? 'https://magic.wizards.com/' : undefined,
          name: 'Readonly Deck',
          format: 'commander',
          valid: true,
          cropImage: null,
          commanderName: null,
          colorIdentity: [],
          updatedAt: '2026-06-26T00:00:00Z',
          likes: 0,
          copies: 0,
          creatorUserId: 'owner-1',
          likedByViewer: false,
          visibility: 'public',
          folderId: null,
          commanders: [],
          cards: [],
          sections: {
            commander: [],
            main: [],
            sideboard: [],
            maybeboard: [],
          },
          owner: { id: 'owner-1', displayName: 'Alber' },
        },
      })),
      likeDeck: vi.fn()
        .mockReturnValueOnce(of({ deck: { id: 'deck-1', likes: 7, likedByViewer: true } }))
        .mockReturnValueOnce(of({ deck: { id: 'deck-1', likes: 6, likedByViewer: false } })),
      copyPrecon: vi.fn().mockReturnValue(of({ deck: { id: 'saved-deck', slug: 'saved-slug' } })),
      copyDeck: vi.fn().mockReturnValue(of({
        deck: { id: 'saved-deck', slug: 'saved-slug', name: 'Readonly Deck', format: 'commander', folderId: null, cards: [] },
        source: { id: 'deck-1', copies: 3 },
      })),
      getCommunityDeckBracketAnalysis: vi.fn().mockReturnValue(of({ bracket: null })),
    };

    await TestBed.configureTestingModule({
      imports: [CommunityDeckDetailPageComponent],
      providers: [
        provideRouter([]),
        importProvidersFrom(LucideAngularModule.pick({ ArrowLeft, Ban, BarChart3, Bell, Biohazard, BookmarkPlus, Bug, Building2, Camera, Check, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Circle, CircleHelp, CircleQuestionMark, CircleUserRound, Copy, Crown, Dices, DoorOpen, EllipsisVertical, Eye, EyeOff, FileDown, FileUp, Flag, FlaskConical, Folder, FolderPlus, Ghost, Gift, Globe, Hammer, Heart, HeartHandshake, History, Image, Info, KeyRound, Layers3, LayoutGrid, Library, Link, Link2Off, List, LoaderCircle, Lock, LogIn, LogOut, MapPin, Maximize2, Menu, MessageCircle, MessageSquare, Minus, MoonStar, MoreVertical, MoveDown, MoveUp, Palette, Pencil, Play, Plus, Radiation, RefreshCcw, Repeat, RotateCcw, RotateCw, Save, ScrollText, Search, SearchX, Send, Settings, ShieldAlert, ShieldCheck, Shuffle, Skull, SlidersHorizontal, Sparkles, Square, Sun, Swords, TabletSmartphone, Tickets, Trash, Trash2, TriangleAlert, Trophy, Unlink2, Upload, UserPlus, UserRoundX, Users, Vote, X, Zap })),
        { provide: CommunityApi, useValue: communityApi },
        {
          provide: CardsApi,
          useValue: {
            get: vi.fn(),
            printings: vi.fn(),
          },
        },
        {
          provide: DeckFormatsApi,
          useValue: {
            list: vi.fn().mockReturnValue(of({ data: [] })),
          },
        },
        { provide: AuthStore, useValue: { isAuthenticated: signal(true), user: signal({ id: 'current-user' }) } },
        { provide: LanguagePreferencesService, useValue: { cardLanguage: () => 'es' } },
        {
          provide: ActivatedRoute,
          useValue: { snapshot: { data: { precon }, paramMap: convertToParamMap({ id: 'deck-1' }) } },
        },
      ],
    }).compileComponents();

    const fixture = TestBed.createComponent(CommunityDeckDetailPageComponent);
    fixture.detectChanges();
    await vi.waitFor(() => expect(fixture.componentInstance.loading()).toBe(false));

    const header = TestBed.inject(PageHeaderStore).state();
    if (precon) {
      expect(header?.actions?.some((action) => action.id === 'like-deck')).toBe(false);
      expect(header?.deckMetrics).toBeNull();
      expect(communityApi.getCommunityDeckBracketAnalysis).not.toHaveBeenCalled();
      expect(communityApi.deck).toHaveBeenCalledWith('deck-1', 'es', true);
      await fixture.componentInstance.saveDeck();
      expect(communityApi.copyPrecon).toHaveBeenCalledWith('deck-1');
      expect(communityApi.copyDeck).not.toHaveBeenCalled();
      expect(fixture.componentInstance.savedDeckIdentifier()).toBe('saved-slug');
      return;
    }

    header?.actions?.find((action) => action.id === 'like-deck')?.execute();
    await vi.waitFor(() => expect(communityApi.likeDeck).toHaveBeenCalledWith('deck-1'));
    expect(fixture.componentInstance.deck()?.likes).toBe(7);
    expect(fixture.componentInstance.deck()?.likedByViewer).toBe(true);
    await vi.waitFor(() => expect(TestBed.inject(PageHeaderStore).state()?.deckMetrics?.likes).toBe(7));
    expect(TestBed.inject(PageHeaderStore).state()?.actions?.find((action) => action.id === 'like-deck')?.disabled).toBe(false);
    expect(TestBed.inject(PageHeaderStore).state()?.actions?.find((action) => action.id === 'like-deck')?.variant).toBe('primary');

    TestBed.inject(PageHeaderStore).state()?.actions?.find((action) => action.id === 'like-deck')?.execute();
    await vi.waitFor(() => expect(communityApi.likeDeck).toHaveBeenCalledTimes(2));
    expect(fixture.componentInstance.deck()?.likes).toBe(6);
    expect(fixture.componentInstance.deck()?.likedByViewer).toBe(false);
    await vi.waitFor(() => expect(TestBed.inject(PageHeaderStore).state()?.deckMetrics?.likes).toBe(6));
    expect(TestBed.inject(PageHeaderStore).state()?.actions?.find((action) => action.id === 'like-deck')?.variant).toBe('secondary');

    await fixture.componentInstance.saveDeck();
    await vi.waitFor(() => expect(communityApi.copyDeck).toHaveBeenCalledWith('deck-1'));
    expect(fixture.componentInstance.deck()?.copies).toBe(3);
    await vi.waitFor(() => expect(TestBed.inject(PageHeaderStore).state()?.deckMetrics?.copies).toBe(3));
    expect(fixture.componentInstance.savedDeckIdentifier()).toBe('saved-slug');
    expect(fixture.componentInstance.saveSuccessModalOpen()).toBe(true);
  });

  it('disables like and save when the viewer owns the community deck', async () => {
    vi.stubGlobal('matchMedia', vi.fn().mockImplementation(() => ({
      matches: false,
      media: '',
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })));

    const communityApi = {
      deck: vi.fn().mockReturnValue(of({
        deck: {
          id: 'deck-1',
          name: 'Own Public Deck',
          format: 'commander',
          valid: true,
          cropImage: null,
          commanderName: null,
          colorIdentity: [],
          updatedAt: '2026-06-26T00:00:00Z',
          likes: 5,
          copies: 2,
          creatorUserId: 'current-user',
          likedByViewer: false,
          visibility: 'public',
          folderId: null,
          commanders: [],
          cards: [],
          sections: {
            commander: [],
            main: [],
            sideboard: [],
            maybeboard: [],
          },
          owner: { id: 'current-user', displayName: 'Alber' },
        },
      })),
      likeDeck: vi.fn(),
      copyDeck: vi.fn(),
      getCommunityDeckBracketAnalysis: vi.fn().mockReturnValue(of({ bracket: null })),
    };

    await TestBed.configureTestingModule({
      imports: [CommunityDeckDetailPageComponent],
      providers: [
        provideRouter([]),
        importProvidersFrom(LucideAngularModule.pick({ ArrowLeft, Ban, BarChart3, Bell, Biohazard, BookmarkPlus, Bug, Building2, Camera, Check, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Circle, CircleHelp, CircleQuestionMark, CircleUserRound, Copy, Crown, Dices, DoorOpen, EllipsisVertical, Eye, EyeOff, FileDown, FileUp, Flag, FlaskConical, Folder, FolderPlus, Ghost, Gift, Globe, Hammer, Heart, HeartHandshake, History, Image, Info, KeyRound, Layers3, LayoutGrid, Library, Link, Link2Off, List, LoaderCircle, Lock, LogIn, LogOut, MapPin, Maximize2, Menu, MessageCircle, MessageSquare, Minus, MoonStar, MoreVertical, MoveDown, MoveUp, Palette, Pencil, Play, Plus, Radiation, RefreshCcw, Repeat, RotateCcw, RotateCw, Save, ScrollText, Search, SearchX, Send, Settings, ShieldAlert, ShieldCheck, Shuffle, Skull, SlidersHorizontal, Sparkles, Square, Sun, Swords, TabletSmartphone, Tickets, Trash, Trash2, TriangleAlert, Trophy, Unlink2, Upload, UserPlus, UserRoundX, Users, Vote, X, Zap })),
        { provide: CommunityApi, useValue: communityApi },
        {
          provide: CardsApi,
          useValue: {
            get: vi.fn(),
            printings: vi.fn(),
          },
        },
        {
          provide: DeckFormatsApi,
          useValue: {
            list: vi.fn().mockReturnValue(of({ data: [] })),
          },
        },
        { provide: AuthStore, useValue: { isAuthenticated: signal(true), user: signal({ id: 'current-user' }) } },
        { provide: LanguagePreferencesService, useValue: { cardLanguage: () => 'es' } },
        {
          provide: ActivatedRoute,
          useValue: { snapshot: { paramMap: convertToParamMap({ id: 'deck-1' }) } },
        },
      ],
    }).compileComponents();

    const fixture = TestBed.createComponent(CommunityDeckDetailPageComponent);
    fixture.detectChanges();
    await vi.waitFor(() => expect(fixture.componentInstance.loading()).toBe(false));

    const header = TestBed.inject(PageHeaderStore).state();
    const likeAction = header?.actions?.find((action) => action.id === 'like-deck');
    const saveAction = header?.actions?.find((action) => action.id === 'save-deck');
    expect(likeAction?.disabled).toBe(true);
    expect(saveAction?.disabled).toBe(true);
    expect(header?.sharedByLabel).toBe('This deck is yours.');
    expect(header?.sharedByOwnDeck).toBe(true);

    likeAction?.execute();
    saveAction?.execute();

    expect(communityApi.likeDeck).not.toHaveBeenCalled();
    expect(communityApi.copyDeck).not.toHaveBeenCalled();
    expect(fixture.componentInstance.saveConfirmationModalOpen()).toBe(false);
  });

  it('optimistically removes an existing like while the unlike request is pending', async () => {
    vi.stubGlobal('matchMedia', vi.fn().mockImplementation(() => ({
      matches: false,
      media: '',
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })));

    const likeResponse = new Subject<{ deck: { id: string; likes: number; likedByViewer: boolean } }>();
    const communityApi = {
      deck: vi.fn().mockReturnValue(of({
        deck: {
          id: 'deck-1',
          name: 'Liked Deck',
          format: 'commander',
          valid: true,
          cropImage: null,
          commanderName: null,
          colorIdentity: [],
          updatedAt: '2026-06-26T00:00:00Z',
          likes: 4,
          copies: 0,
          creatorUserId: 'owner-1',
          likedByViewer: true,
          visibility: 'public',
          folderId: null,
          commanders: [],
          cards: [],
          sections: {
            commander: [],
            main: [],
            sideboard: [],
            maybeboard: [],
          },
          owner: { id: 'owner-1', displayName: 'Alber' },
        },
      })),
      likeDeck: vi.fn().mockReturnValue(likeResponse.asObservable()),
      copyDeck: vi.fn(),
      getCommunityDeckBracketAnalysis: vi.fn().mockReturnValue(of({ bracket: null })),
    };

    await TestBed.configureTestingModule({
      imports: [CommunityDeckDetailPageComponent],
      providers: [
        provideRouter([]),
        importProvidersFrom(LucideAngularModule.pick({ ArrowLeft, Ban, BarChart3, Bell, Biohazard, BookmarkPlus, Bug, Building2, Camera, Check, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Circle, CircleHelp, CircleQuestionMark, CircleUserRound, Copy, Crown, Dices, DoorOpen, EllipsisVertical, Eye, EyeOff, FileDown, FileUp, Flag, FlaskConical, Folder, FolderPlus, Ghost, Gift, Globe, Hammer, Heart, HeartHandshake, History, Image, Info, KeyRound, Layers3, LayoutGrid, Library, Link, Link2Off, List, LoaderCircle, Lock, LogIn, LogOut, MapPin, Maximize2, Menu, MessageCircle, MessageSquare, Minus, MoonStar, MoreVertical, MoveDown, MoveUp, Palette, Pencil, Play, Plus, Radiation, RefreshCcw, Repeat, RotateCcw, RotateCw, Save, ScrollText, Search, SearchX, Send, Settings, ShieldAlert, ShieldCheck, Shuffle, Skull, SlidersHorizontal, Sparkles, Square, Sun, Swords, TabletSmartphone, Tickets, Trash, Trash2, TriangleAlert, Trophy, Unlink2, Upload, UserPlus, UserRoundX, Users, Vote, X, Zap })),
        { provide: CommunityApi, useValue: communityApi },
        {
          provide: CardsApi,
          useValue: {
            get: vi.fn(),
            printings: vi.fn(),
          },
        },
        {
          provide: DeckFormatsApi,
          useValue: {
            list: vi.fn().mockReturnValue(of({ data: [] })),
          },
        },
        { provide: AuthStore, useValue: { isAuthenticated: signal(true), user: signal({ id: 'current-user' }) } },
        { provide: LanguagePreferencesService, useValue: { cardLanguage: () => 'es' } },
        {
          provide: ActivatedRoute,
          useValue: { snapshot: { paramMap: convertToParamMap({ id: 'deck-1' }) } },
        },
      ],
    }).compileComponents();

    const fixture = TestBed.createComponent(CommunityDeckDetailPageComponent);
    fixture.detectChanges();
    await vi.waitFor(() => expect(fixture.componentInstance.loading()).toBe(false));

    expect(TestBed.inject(PageHeaderStore).state()?.actions?.find((action) => action.id === 'like-deck')?.variant).toBe('primary');

    TestBed.inject(PageHeaderStore).state()?.actions?.find((action) => action.id === 'like-deck')?.execute();

    await vi.waitFor(() => expect(communityApi.likeDeck).toHaveBeenCalledWith('deck-1'));
    expect(fixture.componentInstance.deck()?.likedByViewer).toBe(false);
    expect(fixture.componentInstance.deck()?.likes).toBe(3);
    await vi.waitFor(() => expect(TestBed.inject(PageHeaderStore).state()?.actions?.find((action) => action.id === 'like-deck')?.variant).toBe('secondary'));

    likeResponse.next({ deck: { id: 'deck-1', likes: 3, likedByViewer: false } });
    likeResponse.complete();
    await vi.waitFor(() => expect(fixture.componentInstance.liking()).toBe(false));
  });

  it('navigates to the not found page when the community deck is missing', async () => {
    vi.stubGlobal('matchMedia', vi.fn().mockImplementation(() => ({
      matches: false,
      media: '',
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })));

    await TestBed.configureTestingModule({
      imports: [CommunityDeckDetailPageComponent],
      providers: [
        provideRouter([]),
        importProvidersFrom(LucideAngularModule.pick({ ArrowLeft, Ban, BarChart3, Bell, Biohazard, BookmarkPlus, Bug, Building2, Camera, Check, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Circle, CircleHelp, CircleQuestionMark, CircleUserRound, Copy, Crown, Dices, DoorOpen, EllipsisVertical, Eye, EyeOff, FileDown, FileUp, Flag, FlaskConical, Folder, FolderPlus, Ghost, Gift, Globe, Hammer, Heart, HeartHandshake, History, Image, Info, KeyRound, Layers3, LayoutGrid, Library, Link, Link2Off, List, LoaderCircle, Lock, LogIn, LogOut, MapPin, Maximize2, Menu, MessageCircle, MessageSquare, Minus, MoonStar, MoreVertical, MoveDown, MoveUp, Palette, Pencil, Play, Plus, Radiation, RefreshCcw, Repeat, RotateCcw, RotateCw, Save, ScrollText, Search, SearchX, Send, Settings, ShieldAlert, ShieldCheck, Shuffle, Skull, SlidersHorizontal, Sparkles, Square, Sun, Swords, TabletSmartphone, Tickets, Trash, Trash2, TriangleAlert, Trophy, Unlink2, Upload, UserPlus, UserRoundX, Users, Vote, X, Zap })),
        {
          provide: CommunityApi,
          useValue: {
            deck: vi.fn().mockReturnValue(throwError(() => new HttpErrorResponse({ status: 404 }))),
            copyDeck: vi.fn(),
            likeDeck: vi.fn(),
            getCommunityDeckBracketAnalysis: vi.fn(),
          },
        },
        {
          provide: DeckFormatsApi,
          useValue: {
            list: vi.fn().mockReturnValue(of({ data: [] })),
          },
        },
        {
          provide: CardsApi,
          useValue: {
            get: vi.fn(),
            printings: vi.fn(),
          },
        },
        { provide: AuthStore, useValue: { isAuthenticated: signal(false), user: signal(null) } },
        { provide: LanguagePreferencesService, useValue: { cardLanguage: () => 'es' } },
        {
          provide: ActivatedRoute,
          useValue: { snapshot: { paramMap: convertToParamMap({ id: 'missing-deck' }) } },
        },
      ],
    }).compileComponents();

    const router = TestBed.inject(Router);
    const navigateSpy = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);
    const fixture = TestBed.createComponent(CommunityDeckDetailPageComponent);
    fixture.detectChanges();
    await vi.waitFor(() => expect(navigateSpy).toHaveBeenCalledWith('/404', { replaceUrl: true }));

    expect(navigateSpy).toHaveBeenCalledWith('/404', { replaceUrl: true });
  });
});

function bracketFixture(): DeckBracketEstimate {
  return {
    bracket: 3,
    label: 'Upgraded',
    confidence: 'medium',
    method: 'commander_brackets_beta_v1',
    floor: 1,
    ceiling: 5,
    ruleBreakers: [],
    differences: {
      themeScore: 40,
      staplesScore: 60,
      speedScore: 45,
      metagameScore: 30,
      manaEfficiencyScore: 50,
    },
    officialSignals: {
      gameChangers: { count: 1, cards: [], status: 'detected' },
      massLandDenial: { detected: false, count: 0, cards: [] },
      extraTurns: { count: 0, cards: [], chainsOrLoops: false },
      twoCardCombos: { count: 0, beforeTurnSix: false, lateGameOnly: false },
      nonLandTutors: { count: 0, cards: [], efficientCount: 0 },
    },
    reasonCodes: [],
    reasons: ['Upgraded deck signals detected.'],
    warnings: [],
    explanation: {
      short: 'Estimated as Bracket 3.',
      long: 'Estimated as Bracket 3.',
      officialCriteria: [
        { bracket: 3, label: 'Upgraded', summary: 'Upgraded decks with staples.' },
      ],
      detectedSignalsExplanation: [],
      ruleBreakersExplanation: [],
      differenceModel: {
        theme: 'Theme',
        staples: 'Staples',
        speed: 'Speed',
        metagame: 'Metagame',
        manaEfficiency: 'Mana efficiency',
      },
      reasonCodes: [],
    },
  };
}

function communityDeckFixture(): CommunityDeckDetail {
  return {
    id: 'deck-1',
    name: 'Readonly Deck',
    format: 'commander',
    valid: true,
    cropImage: null,
    commanderName: 'Atraxa, Grand Unifier',
    colorIdentity: ['W', 'U', 'B', 'G'],
    updatedAt: '2026-06-26T00:00:00Z',
    likes: 0,
    copies: 0,
    creatorUserId: 'user-1',
    likedByViewer: false,
    visibility: 'public',
    publicSlug: 'readonly-deck-a7f3c9d2',
    folderId: null,
    commanders: [{
      id: 'card-1',
      scryfallId: 'card-1',
      name: 'Atraxa, Grand Unifier',
      manaCost: '{G}{W}{U}{B}',
      typeLine: 'Legendary Creature',
      oracleText: null,
      colors: ['G', 'W', 'U', 'B'],
      colorIdentity: ['G', 'W', 'U', 'B'],
      legalities: { commander: 'legal' },
      imageUris: {},
      layout: 'normal',
      commanderLegal: true,
      set: null,
      collectorNumber: null,
    }],
    cards: [{
      id: 'deck-card-1',
      quantity: 1,
      section: 'commander',
      card: {
        id: 'card-1',
        scryfallId: 'card-1',
        name: 'Atraxa, Grand Unifier',
        manaCost: '{G}{W}{U}{B}',
        typeLine: 'Legendary Creature',
        oracleText: null,
        colors: ['G', 'W', 'U', 'B'],
        colorIdentity: ['G', 'W', 'U', 'B'],
        legalities: { commander: 'legal' },
        imageUris: {},
        layout: 'normal',
        commanderLegal: true,
        set: null,
        collectorNumber: null,
      },
    }],
    sections: {
      commander: [],
      main: [],
      sideboard: [],
      maybeboard: [],
    },
    owner: {
      id: 'owner-1',
      displayName: 'Alber',
      displayNameStyle: { type: 'preset', presetId: 'obsidian-crown', textColor: '#ffeeaa' },
    },
  };
}
