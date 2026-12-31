import { HttpErrorResponse } from '@angular/common/http';
import { importProvidersFrom, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, Router, convertToParamMap, provideRouter } from '@angular/router';
import { ArrowLeft, Ban, BarChart3, Bell, Biohazard, BookmarkPlus, Bug, Building2, Camera, Check, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Circle, CircleHelp, CircleQuestionMark, CircleUserRound, Copy, Crown, Dices, DoorOpen, EllipsisVertical, Eye, EyeOff, FileDown, FileUp, Flag, FlaskConical, Folder, FolderPlus, Ghost, Gift, Globe, Hammer, Heart, HeartHandshake, History, Image, Info, KeyRound, Layers3, LayoutGrid, Library, Link, Link2Off, List, LoaderCircle, Lock, LogIn, LogOut, LucideAngularModule, MapPin, Maximize2, Menu, MessageCircle, MessageSquare, Minus, MoonStar, MoreVertical, MoveDown, MoveUp, Palette, Pencil, Play, Plus, Radiation, RefreshCcw, Repeat, RotateCcw, RotateCw, Save, ScrollText, Search, SearchX, Send, Settings, ShieldAlert, ShieldCheck, Shuffle, Skull, SlidersHorizontal, Sparkles, Square, Sun, Swords, TabletSmartphone, Tickets, Trash, Trash2, TriangleAlert, Trophy, Unlink2, Upload, UserPlus, UserRoundX, Users, Vote, X, Zap } from 'lucide-angular';
import { of, Subject, throwError } from 'rxjs';
import { CardsApi } from '../../../core/api/cards.api';
import { DeckFoldersApi } from '../../../core/api/deck-folders.api';
import { DeckFormatsApi } from '../../../core/api/deck-formats.api';
import { DecksApi } from '../../../core/api/decks.api';
import { ContentSafetyService } from '../../../core/content-safety/content-safety.service';
import { Card } from '../../../core/models/card.model';
import { Deck, DeckFolder } from '../../../core/models/deck.model';
import { DeckListComponent } from './deck-list.component';
import { DeviceProfileService } from '../../../shared/services/device-profile.service';
import { PLAYMAT_OPTIONS } from './components/create-playmat-spoiler/create-playmat-spoiler.component';
import { SLEEVE_OPTIONS } from './components/create-sleeve-spoiler/create-sleeve-spoiler.component';

describe('DeckListComponent', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [DeckListComponent],
      providers: [
        provideRouter([]),
        importProvidersFrom(LucideAngularModule.pick({ ArrowLeft, Ban, BarChart3, Bell, Biohazard, BookmarkPlus, Bug, Building2, Camera, Check, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Circle, CircleHelp, CircleQuestionMark, CircleUserRound, Copy, Crown, Dices, DoorOpen, EllipsisVertical, Eye, EyeOff, FileDown, FileUp, Flag, FlaskConical, Folder, FolderPlus, Ghost, Gift, Globe, Hammer, Heart, HeartHandshake, History, Image, Info, KeyRound, Layers3, LayoutGrid, Library, Link, Link2Off, List, LoaderCircle, Lock, LogIn, LogOut, MapPin, Maximize2, Menu, MessageCircle, MessageSquare, Minus, MoonStar, MoreVertical, MoveDown, MoveUp, Palette, Pencil, Play, Plus, Radiation, RefreshCcw, Repeat, RotateCcw, RotateCw, Save, ScrollText, Search, SearchX, Send, Settings, ShieldAlert, ShieldCheck, Shuffle, Skull, SlidersHorizontal, Sparkles, Square, Sun, Swords, TabletSmartphone, Tickets, Trash, Trash2, TriangleAlert, Trophy, Unlink2, Upload, UserPlus, UserRoundX, Users, Vote, X, Zap })),
        { provide: CardsApi, useValue: { search: vi.fn().mockReturnValue(of({ data: [] })) } },
        {
          provide: DecksApi,
          useValue: {
            list: vi.fn().mockReturnValue(of({ data: [] })),
            summary: vi.fn().mockReturnValue(of(null)),
            create: vi.fn().mockReturnValue(of({ deck: savedDeck() })),
            quickBuild: vi.fn().mockReturnValue(of({ deck: savedDeck(), missing: [] })),
            importDecklist: vi.fn().mockReturnValue(of({
              deck: savedDeck(),
              missing: [],
              summary: {
                format: 'plain',
                parsedCards: 1,
                totalCards: 1,
                resolvedCards: 1,
                importedCards: 1,
                missingCards: 0,
                commanderCount: 0,
                mainCount: 1,
              },
            })),
            update: vi.fn().mockReturnValue(of({ deck: savedDeck() })),
            delete: vi.fn().mockReturnValue(of(undefined)),
          },
        },
        {
          provide: DeckFoldersApi,
          useValue: {
            list: vi.fn().mockReturnValue(of({ data: [] })),
            summary: vi.fn().mockReturnValue(of(null)),
            create: vi.fn().mockReturnValue(of({ folder: savedFolder() })),
            rename: vi.fn().mockReturnValue(of({ folder: savedFolder() })),
            delete: vi.fn().mockReturnValue(of(undefined)),
          },
        },
        { provide: DeckFormatsApi, useValue: { list: vi.fn().mockReturnValue(of({ data: [] })) } },
      ],
    }).compileComponents();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('loads only the requested next page and preserves the cursor on failure', async () => {
    const api = TestBed.inject(DecksApi);
    const fixture = TestBed.createComponent(DeckListComponent);
    const store = fixture.componentInstance.store;
    await store.reloadAll();
    const deck = savedDeck();
    store.decks.set([deck]);
    store.nextCursor.set('next');
    vi.mocked(api.list).mockReturnValueOnce(throwError(() => new Error('offline')));
    await store.loadPage(true);
    expect(store.nextCursor()).toBe('next');
    expect(store.decks()).toEqual([deck]);
    vi.mocked(api.list).mockReturnValueOnce(of({ data: [deck, { ...deck, id: 'second' }], nextCursor: null }));
    await store.loadPage(true);
    expect(store.decks().map(item => item.id)).toEqual([deck.id, 'second']);
    expect(store.nextCursor()).toBeNull();
    expect(api.list).toHaveBeenLastCalledWith(null, false, expect.objectContaining({ cursor: 'next' }));
  });

  it('discards a late page when a newer filter response has arrived', async () => {
    const api = TestBed.inject(DecksApi);
    const fixture = TestBed.createComponent(DeckListComponent);
    const store = fixture.componentInstance.store;
    await store.reloadAll();
    const oldPage = new Subject<{ data: Deck[]; nextCursor: string | null }>();
    vi.mocked(api.list).mockReturnValueOnce(oldPage);
    const older = store.loadPage();
    vi.mocked(api.list).mockReturnValueOnce(of({ data: [{ ...savedDeck(), id: 'new' }], nextCursor: null }));
    await store.loadPage();
    oldPage.next({ data: [{ ...savedDeck(), id: 'old' }], nextCursor: 'obsolete' });
    await older;
    expect(store.decks().map(item => item.id)).toEqual(['new']);
    expect(store.nextCursor()).toBeNull();
    expect(store.loadingMore()).toBe(false);
  });

  it('selects public visibility by default in the create deck modal', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.openCreateModal();
    fixture.detectChanges();

    expect(fixture.componentInstance.store.newDeckVisibility).toBe('public');
    expect(fixture.nativeElement.querySelector('app-modal.create-deck-modal')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('app-modal.create-deck-modal')?.classList).toContain('create-deck-modal--form');

    fixture.componentInstance.store.newDeckVisibility = 'private';
    fixture.componentInstance.store.closeCreateModal();
    fixture.componentInstance.store.openCreateModal();
    fixture.detectChanges();

    expect(fixture.componentInstance.store.newDeckVisibility).toBe('public');
  });

  it('keeps create and edit dialogs open when content safety rejects a name', async () => {
    const contentSafety = TestBed.inject(ContentSafetyService);
    vi.spyOn(contentSafety, 'hasProhibitedContent').mockReturnValue(true);
    const showProhibitedContentModal = vi.spyOn(contentSafety, 'showProhibitedContentModal');
    const fixture = TestBed.createComponent(DeckListComponent);
    const store = fixture.componentInstance.store;

    store.openFolderCreateModal();
    store.newFolderName = 'Rejected folder';
    await store.createFolder();
    expect(store.folderCreateModalOpen()).toBe(true);

    store.openRenameFolderModal(savedFolder({ name: 'Original folder' }));
    store.renameFolderName = 'Rejected rename';
    await store.renameFolder();
    expect(store.folderRenameModalOpen()).toBe(true);

    store.openCreateModal();
    store.newDeckName = 'Rejected deck';
    store.newDeckCreateEmpty = true;
    await store.create();
    expect(store.createModalOpen()).toBe(true);

    store.openDeckEditModal(savedDeck({ name: 'Original deck' }));
    store.editDeckName = 'Rejected deck rename';
    await store.saveDeckEdit();
    expect(store.deckEditModalOpen()).toBe(true);

    expect(showProhibitedContentModal).toHaveBeenCalledTimes(4);
  });

  it('sorts unfiled decks by name before root folders', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.folders.set([
      savedFolder({ id: 'folder-charlie', name: 'Charlie Folder' }),
    ]);
    fixture.componentInstance.store.decks.set([
      savedDeck({ id: 'deck-delta', name: 'Delta Deck', folderId: null }),
      savedDeck({ id: 'deck-alpha', name: 'Alpha Deck', folderId: null }),
    ]);
    fixture.componentInstance.store.loading.set(false);
    fixture.detectChanges();

    const names = Array.from(
      fixture.nativeElement.querySelectorAll('.deck-card-topline strong') as NodeListOf<HTMLElement>,
    ).map((element) => element.textContent?.trim());

    expect(names).toEqual(['Alpha Deck', 'Delta Deck', 'Charlie Folder']);
  });

  it('derives folder select options from loaded folders', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.folders.set([
      savedFolder({ id: 'folder-1', name: 'Folder One' }),
    ]);

    expect(fixture.componentInstance.folderOptions()).toEqual([
      { id: '', labelKey: 'deckBuilder.deckList.noFolder' },
      { id: 'folder-1', name: 'Folder One' },
    ]);
  });

  it('saves the selected edit folder with the deck update payload', async () => {
    const decksApi = TestBed.inject(DecksApi);
    const updateDeck = vi.spyOn(decksApi, 'update').mockReturnValue(of({
      deck: savedDeck({
        id: 'deck-1',
        name: 'Renamed Deck',
        visibility: 'public',
        folderId: null,
      }),
    }));
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();
    const deck = savedDeck({ id: 'deck-1', name: 'Original Deck', folderId: 'folder-1' });

    fixture.componentInstance.store.decks.set([deck]);
    fixture.componentInstance.store.openDeckEditModal(deck);
    fixture.componentInstance.store.editDeckName = 'Renamed Deck';
    fixture.componentInstance.store.editDeckVisibility = 'public';
    fixture.componentInstance.store.editDeckFolderId = '';
    await fixture.componentInstance.store.saveDeckEdit();

    expect(updateDeck).toHaveBeenCalledWith('deck-1', {
      name: 'Renamed Deck',
      visibility: 'public',
      folderId: null,
    });
  });

  it('saves changed playmat and sleeve names with the edited deck', async () => {
    const decksApi = TestBed.inject(DecksApi);
    const updateDeck = vi.spyOn(decksApi, 'update').mockReturnValue(of({
      deck: savedDeck({
        id: 'deck-1',
        backgroundName: 'free_g_2',
        sleevesName: 'azorius_1',
      }),
    }));
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();
    const deck = savedDeck({ id: 'deck-1', name: 'Original Deck' });

    fixture.componentInstance.store.openDeckEditModal(deck);
    fixture.componentInstance.store.editDeckBackgroundName = 'free_g_2';
    fixture.componentInstance.store.editDeckSleevesName = 'azorius_1';
    await fixture.componentInstance.store.saveDeckEdit();

    expect(updateDeck).toHaveBeenCalledWith('deck-1', {
      name: 'Original Deck',
      visibility: 'private',
      folderId: null,
      backgroundName: 'free_g_2',
      sleevesName: 'azorius_1',
    });
  });

  it('creates a deck with the selected playmat and sleeves', async () => {
    const decksApi = TestBed.inject(DecksApi);
    const createDeck = vi.spyOn(decksApi, 'create');
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.openCreateModal();
    fixture.componentInstance.store.newDeckName = 'Cosmetic Deck';
    fixture.componentInstance.store.createdDecklist = '1 Sol Ring';
    fixture.componentInstance.store.newDeckBackgroundName.set('free_g_2');
    fixture.componentInstance.store.newDeckSleevesName.set('azorius_1');
    await fixture.componentInstance.store.create();

    expect(createDeck).toHaveBeenCalledWith('Cosmetic Deck', null, 'public', 'commander', {
      backgroundName: 'free_g_2',
      sleevesName: 'azorius_1',
    });
  });

  it('disables edit deck save until the form has valid changes', async () => {
    const decksApi = TestBed.inject(DecksApi);
    const updateDeck = vi.spyOn(decksApi, 'update');
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();
    const deck = savedDeck({ id: 'deck-1', name: 'Original Deck', visibility: 'private', folderId: null });

    fixture.componentInstance.store.openDeckEditModal(deck);
    fixture.detectChanges();

    let saveButton = fixture.nativeElement.querySelector('.modal-panel footer button:last-child') as HTMLButtonElement | null;
    expect(fixture.componentInstance.store.canSaveDeckEdit()).toBe(false);
    expect(saveButton?.disabled).toBe(true);

    await fixture.componentInstance.store.saveDeckEdit();
    expect(updateDeck).not.toHaveBeenCalled();

    fixture.componentInstance.store.editDeckVisibility = 'public';
    fixture.detectChanges();

    saveButton = fixture.nativeElement.querySelector('.modal-panel footer button:last-child') as HTMLButtonElement | null;
    expect(fixture.componentInstance.store.canSaveDeckEdit()).toBe(true);
    expect(saveButton?.disabled).toBe(false);
  });

  it('does not save an edited deck name over the length limit', async () => {
    const decksApi = TestBed.inject(DecksApi);
    const updateDeck = vi.spyOn(decksApi, 'update');
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();
    const deck = savedDeck({ id: 'deck-1', name: 'Original Deck' });

    fixture.componentInstance.store.openDeckEditModal(deck);
    fixture.componentInstance.store.editDeckName = 'x'.repeat(fixture.componentInstance.store.maxDeckNameLength + 1);
    await fixture.componentInstance.store.saveDeckEdit();

    expect(fixture.componentInstance.store.isEditDeckNameTooLong()).toBe(true);
    expect(updateDeck).not.toHaveBeenCalled();
  });

  it('does not create or rename folders over the length limit', async () => {
    const deckFoldersApi = TestBed.inject(DeckFoldersApi);
    const createFolder = vi.spyOn(deckFoldersApi, 'create');
    const renameFolder = vi.spyOn(deckFoldersApi, 'rename');
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();
    const tooLongName = 'x'.repeat(fixture.componentInstance.store.maxFolderNameLength + 1);

    fixture.componentInstance.store.newFolderName = tooLongName;
    await fixture.componentInstance.store.createFolder();
    fixture.componentInstance.store.openRenameFolderModal(savedFolder({ id: 'folder-1', name: 'Folder One' }));
    fixture.componentInstance.store.renameFolderName = tooLongName;
    await fixture.componentInstance.store.renameFolder();

    expect(fixture.componentInstance.store.isNewFolderNameTooLong()).toBe(true);
    expect(fixture.componentInstance.store.isRenameFolderNameTooLong()).toBe(true);
    expect(createFolder).not.toHaveBeenCalled();
    expect(renameFolder).not.toHaveBeenCalled();
  });

  it('disables rename folder save until the form has valid changes', async () => {
    const deckFoldersApi = TestBed.inject(DeckFoldersApi);
    const renameFolder = vi.spyOn(deckFoldersApi, 'rename');
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.openRenameFolderModal(savedFolder({
      id: 'folder-1',
      name: 'Folder One',
      visibility: 'private',
    }));
    fixture.detectChanges();

    let saveButton = fixture.nativeElement.querySelector('.modal-panel footer button:last-child') as HTMLButtonElement | null;
    expect(fixture.componentInstance.store.canSaveFolderRename()).toBe(false);
    expect(saveButton?.disabled).toBe(true);

    await fixture.componentInstance.store.renameFolder();
    expect(renameFolder).not.toHaveBeenCalled();

    fixture.componentInstance.store.renameFolderName = 'Folder Two';
    fixture.detectChanges();

    saveButton = fixture.nativeElement.querySelector('.modal-panel footer button:last-child') as HTMLButtonElement | null;
    expect(fixture.componentInstance.store.canSaveFolderRename()).toBe(true);
    expect(saveButton?.disabled).toBe(false);
  });

  it('renders the edit deck folder select from loaded folders', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();
    const deck = savedDeck({ id: 'deck-1', name: 'Original Deck', folderId: 'folder-1' });

    fixture.componentInstance.store.folders.set([
      savedFolder({ id: 'folder-1', name: 'Folder One' }),
    ]);
    fixture.componentInstance.store.openDeckEditModal(deck);
    fixture.detectChanges();

    const folderInput = fixture.nativeElement.querySelector('input[name="editDeckFolder"]') as HTMLInputElement | null;

    expect(folderInput).not.toBeNull();
    expect(folderInput?.value).toBe('folder-1');
    expect(fixture.nativeElement.textContent).toContain('Folder One');
  });

  it('hides the edit deck folder select when there are no folders', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.folders.set([]);
    fixture.componentInstance.store.openDeckEditModal(savedDeck({ id: 'deck-1', name: 'Original Deck' }));
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('input[name="editDeckFolder"]')).toBeNull();
  });

  it('navigates from edit deck cosmetics to each selector and returns with Back', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.openDeckEditModal(savedDeck({ id: 'deck-1', name: 'Original Deck' }));
    fixture.detectChanges();

    const previewButtons = fixture.nativeElement.querySelectorAll('.create-cosmetics-preview') as NodeListOf<HTMLButtonElement>;
    previewButtons[0].click();
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('app-create-playmat-spoiler')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('input[name="editDeckName"]')).toBeNull();

    (fixture.nativeElement.querySelector('.modal-back-button button') as HTMLButtonElement | null)?.click();
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('app-create-playmat-spoiler')).toBeNull();
    expect(fixture.nativeElement.querySelector('input[name="editDeckName"]')).not.toBeNull();

    (fixture.nativeElement.querySelectorAll('.create-cosmetics-preview') as NodeListOf<HTMLButtonElement>)[1].click();
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('app-create-sleeve-spoiler')).not.toBeNull();

    (fixture.nativeElement.querySelector('.modal-back-button button') as HTMLButtonElement | null)?.click();
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('app-create-sleeve-spoiler')).toBeNull();
    expect(fixture.nativeElement.querySelector('input[name="editDeckName"]')).not.toBeNull();
  });

  it('updates edit deck cosmetic previews when each selection is applied', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.openDeckEditModal(savedDeck({
      id: 'deck-1',
      backgroundName: 'free_g_2',
      sleevesName: 'azorius_1',
    }));
    fixture.detectChanges();

    let playmatPreview = fixture.nativeElement.querySelector('.create-cosmetics-preview-image--playmat') as HTMLImageElement;
    let sleevePreview = fixture.nativeElement.querySelector('.create-cosmetics-preview-image--sleeve') as HTMLImageElement;
    expect(playmatPreview.getAttribute('src')).toBe('/assets/images/playmat/free_g_2.webp');
    expect(sleevePreview.getAttribute('src')).toBe('/assets/images/sleeves/azorius_1.webp');

    fixture.componentInstance.openPlaymatEditor('edit');
    fixture.componentInstance.selectDraftPlaymat(PLAYMAT_OPTIONS[1].path);
    fixture.componentInstance.savePlaymatSelection();
    fixture.componentInstance.openSleeveEditor('edit');
    fixture.componentInstance.selectDraftSleeve(SLEEVE_OPTIONS[1].path);
    fixture.componentInstance.saveSleeveSelection();
    fixture.detectChanges();

    playmatPreview = fixture.nativeElement.querySelector('.create-cosmetics-preview-image--playmat') as HTMLImageElement;
    sleevePreview = fixture.nativeElement.querySelector('.create-cosmetics-preview-image--sleeve') as HTMLImageElement;
    expect(playmatPreview.getAttribute('src')).toBe(PLAYMAT_OPTIONS[1].path);
    expect(sleevePreview.getAttribute('src')).toBe(SLEEVE_OPTIONS[1].path);
  });

  it('does not open the deck article when clicking a deck action', async () => {
    const router = TestBed.inject(Router);
    const navigate = vi.spyOn(router, 'navigate').mockResolvedValue(true);
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.decks.set([
      savedDeck({ id: 'deck-1', name: 'Deck One', folderId: null }),
    ]);
    fixture.componentInstance.store.loading.set(false);
    fixture.detectChanges();

    const trigger = fixture.nativeElement.querySelector('app-deck-list-card .deck-card-actions-trigger') as HTMLButtonElement;
    trigger.click();
    fixture.detectChanges();
    const editButton = fixture.nativeElement.querySelector('app-deck-list-card [role="menuitem"]') as HTMLButtonElement;
    editButton.click();

    expect(fixture.componentInstance.store.deckEditModalOpen()).toBe(true);
    expect(navigate).not.toHaveBeenCalled();
  });

  it('does not enter a folder when clicking a folder action', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.folders.set([
      savedFolder({ id: 'folder-1', name: 'Folder One' }),
    ]);
    fixture.componentInstance.store.loading.set(false);
    fixture.detectChanges();

    const trigger = fixture.nativeElement.querySelector('.folder-list-row .deck-card-actions-trigger') as HTMLButtonElement;
    trigger.click();
    fixture.detectChanges();
    const renameButton = fixture.nativeElement.querySelector('.folder-list-row [role="menuitem"]') as HTMLButtonElement;
    renameButton.click();

    expect(fixture.componentInstance.store.folderRenameModalOpen()).toBe(true);
    expect(fixture.componentInstance.store.currentFolderId()).toBeNull();
  });

  it('hides create folder inside a folder and defaults new decks to that folder', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.folders.set([
      savedFolder({ id: 'folder-1', name: 'Folder One' }),
    ]);
    fixture.componentInstance.store.currentFolderId.set('folder-1');
    fixture.detectChanges();

    const actionsText = (fixture.nativeElement.querySelector('.deck-primary-actions') as HTMLElement).textContent ?? '';
    fixture.componentInstance.store.openCreateModal();

    expect(actionsText).toContain('Create deck');
    expect(actionsText).not.toContain('Create folder');
    expect(fixture.componentInstance.store.newDeckFolderId).toBe('folder-1');
  });

  it('builds mana color percentages from all deck color symbols', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.decks.set([
      savedDeck({ id: 'deck-1', commanders: [commanderCard()] }),
    ]);
    expect(fixture.componentInstance.store.manaColorStats()).toEqual([]);

    fixture.componentInstance.store.folders.set([
      savedFolder({ id: 'folder-1', name: 'Folder One' }),
      savedFolder({ id: 'folder-2', name: 'Folder Two' }),
    ]);
    fixture.componentInstance.store.decks.set([
      savedDeck({ id: 'deck-1', commanders: [commanderCard()] }),
      savedDeck({ id: 'deck-2', commanders: [] }),
    ]);
    expect(fixture.componentInstance.store.manaColorStats()).toEqual([]);

    fixture.componentInstance.store.decks.set([
      savedDeck({ id: 'deck-1', commanders: [commanderCard()] }),
      savedDeck({ id: 'deck-2', commanders: [secondCommanderCard()] }),
    ]);

    expect(fixture.componentInstance.store.manaColorStats()).toEqual([
      { color: 'W', percentage: 17 },
      { color: 'U', percentage: 33 },
      { color: 'B', percentage: 33 },
      { color: 'R', percentage: 0 },
      { color: 'G', percentage: 17 },
      { color: 'C', percentage: 0 },
    ]);
  });

  it('only collapses filter options on mobile layouts', async () => {
    const isMobileLayout = signal(false);
    TestBed.overrideProvider(DeviceProfileService, { useValue: { isMobileLayout } });
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;
    const options = element.querySelector<HTMLElement>('#deck-list-filter-options')!;
    expect(element.querySelector('.deck-filters-toggle')).toBeNull();
    expect(options.classList.contains('is-collapsed')).toBe(false);
    expect(options.querySelector('input[type="search"]')).not.toBeNull();

    isMobileLayout.set(true);
    fixture.detectChanges();
    const toggle = element.querySelector<HTMLButtonElement>('.deck-filters-toggle')!;
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    expect(options.classList.contains('is-collapsed')).toBe(true);
    toggle.click();
    fixture.detectChanges();
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    expect(options.classList.contains('is-collapsed')).toBe(false);
    toggle.click();
    fixture.detectChanges();
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    isMobileLayout.set(false);
    fixture.detectChanges();
    expect(element.querySelector('.deck-filters-toggle')).toBeNull();
    expect(options.classList.contains('is-collapsed')).toBe(false);
  });

  it('filters decks by deck name and not commander name', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.decks.set([
      savedDeck({ id: 'deck-1', name: 'Zurgito', commanders: [commanderCard()] }),
      savedDeck({ id: 'deck-2', name: 'dede', commanders: [secondCommanderCard()] }),
    ]);
    fixture.componentInstance.store.setSearchQuery('ie');

    expect(fixture.componentInstance.store.visibleUnfiledDecks()).toEqual([]);
  });

  it('limits the deck search query to 20 characters', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.setSearchQuery('x'.repeat(fixture.componentInstance.store.maxDeckSearchLength + 1));

    expect(fixture.componentInstance.store.searchQuery()).toHaveLength(fixture.componentInstance.store.maxDeckSearchLength);
  });

  it('opens the create deck flow when the route requests an import intent', () => {
    TestBed.overrideProvider(ActivatedRoute, {
      useValue: {
        snapshot: {
          queryParamMap: convertToParamMap({ intent: 'import', next: '/rooms' }),
        },
      },
    });

    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();

    expect(fixture.componentInstance.store.createModalOpen()).toBe(true);
    expect(fixture.componentInstance.store.createSuccessPrimaryLabel()).toBe('deckBuilder.deckList.continueToRooms');
  });

  it('continues to rooms after a deck flow started from a SEO CTA', () => {
    TestBed.overrideProvider(ActivatedRoute, {
      useValue: {
        snapshot: {
          queryParamMap: convertToParamMap({ intent: 'import', next: '/rooms' }),
        },
      },
    });
    const router = TestBed.inject(Router);
    const navigateByUrl = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();

    fixture.componentInstance.store.createSuccessDeck.set(savedDeck());
    fixture.componentInstance.store.createSuccessModalOpen.set(true);
    fixture.componentInstance.store.openCreatedDeckFromSuccess();

    expect(navigateByUrl).toHaveBeenCalledWith('/rooms');
  });

  it('turns the delete deck modal into an info message when the deck is in use', async () => {
    const decksApi = TestBed.inject(DecksApi);
    vi.spyOn(decksApi, 'delete').mockReturnValue(throwError(() => new HttpErrorResponse({
      status: 409,
      error: {
        code: 'deck.in_use',
        error: 'This deck cannot be deleted because it is being used in a game.',
      },
    })));
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();
    const deck: Deck = {
      id: 'deck-1',
      name: 'Active Deck',
      format: 'commander',
      folderId: null,
    };

    fixture.componentInstance.store.decks.set([deck]);
    fixture.componentInstance.store.deleteDeck(deck);
    await fixture.componentInstance.store.confirmDeleteDeck();

    expect(fixture.componentInstance.store.deleteModalOpen()).toBe(true);
    expect(fixture.componentInstance.store.deleteModalTitle()).toBe('Deck in use');
    expect(fixture.componentInstance.store.deleteModalMessage()).toBe('This deck cannot be deleted because it is being used in a game.');
    expect(fixture.componentInstance.store.deleteModalPrimaryLabel()).toBe('OK');
    expect(fixture.componentInstance.store.deleteModalShowsSecondary()).toBe(false);
    expect(decksApi.delete).toHaveBeenCalledWith('deck-1');
  });

  it('shows a saved deck confirmation after a successful create flow', async () => {
    vi.mocked(TestBed.inject(DecksApi).importDecklist).mockReturnValueOnce(of({
      deck: savedDeck(),
      missing: [],
      summary: {
        format: 'archidekt', parsedCards: 86, totalCards: 119, importedCards: 119,
        resolvedCards: 119, missingCards: 0, commanderCount: 1, mainCount: 99,
        maybeboardCount: 19, playableTotal: 100,
      },
    }));
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.newDeckName = 'Saved Deck';
    fixture.componentInstance.store.createdDecklist = '1x Ghyrson Starn, Kelermorph (40k) 124 [Commander{top}]';
    fixture.componentInstance.store.openCreateModal();
    await fixture.componentInstance.store.create();

    expect(fixture.componentInstance.store.createModalOpen()).toBe(false);
    expect(fixture.componentInstance.store.createSuccessModalOpen()).toBe(true);
    expect(fixture.componentInstance.store.createSuccessMessage()).toBe('deckBuilder.deckList.createSuccessMessage');
  });

  it('shows the playable count when an import resolves every card but has only 83 playable cards', async () => {
    vi.mocked(TestBed.inject(DecksApi).importDecklist).mockReturnValueOnce(of({
      deck: savedDeck(),
      missing: [],
      summary: {
        format: 'plain', parsedCards: 75, totalCards: 83, importedCards: 83,
        resolvedCards: 83, missingCards: 0, commanderCount: 1, mainCount: 82, playableTotal: 83,
      },
    }));
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();
    const store = fixture.componentInstance.store;
    store.openCreateModal();
    store.newDeckName = 'Zombies';
    store.createdDecklist = 'Commander\n1 Muldrotha, the Gravetide\nDeck\n82 Island';
    await store.create();
    fixture.detectChanges();

    expect(store.createFormLocked()).toBe(true);
    expect(store.hasCreateImportError()).toBe(false);
    expect(store.createdImportStats()).toEqual({
      parsedCards: 75, importedCards: 83, missingCards: 0, invalidSize: 83,
    });
    expect(fixture.nativeElement.querySelector('.create-import-result').textContent).toContain('83');
  });

  it('reloads the deck list when returning from the saved deck confirmation', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();
    const reloadAll = vi.spyOn(fixture.componentInstance.store, 'reloadAll').mockResolvedValue(undefined);

    fixture.componentInstance.store.createSuccessDeck.set(savedDeck());
    fixture.componentInstance.store.createSuccessModalOpen.set(true);

    await fixture.componentInstance.store.returnToDeckListFromSuccess();

    expect(fixture.componentInstance.store.createSuccessModalOpen()).toBe(false);
    expect(fixture.componentInstance.store.createSuccessDeck()).toBeNull();
    expect(reloadAll).toHaveBeenCalledOnce();
  });

  it('hides commander and import fields when creating an empty deck', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.formats.set([
      { id: 'commander', name: 'Commander', minCards: 100, maxCards: 100, hasCommander: true },
    ]);
    fixture.componentInstance.store.openCreateModal();
    fixture.componentInstance.store.setNewDeckCreateEmpty(true);
    fixture.detectChanges();

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Create empty deck');
    expect(fixture.nativeElement.querySelector('label[for="commanderSearch"]')).toBeNull();
    expect(fixture.nativeElement.querySelector('app-card-autocomplete')).toBeNull();
    expect(fixture.nativeElement.querySelector('textarea[name="createdDecklist"]')).toBeNull();
    expect(fixture.nativeElement.querySelector('input[type="file"]')).toBeNull();
    expect(fixture.nativeElement.querySelector('.app-disclaimer-callout')).toBeNull();
  });

  it('replaces the create form with the sleeve selector and applies the selected sleeve to the deck draft', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.formats.set([
      { id: 'commander', name: 'Commander', minCards: 100, maxCards: 100, hasCommander: true },
    ]);
    fixture.componentInstance.store.newDeckFormatId = 'commander';
    fixture.componentInstance.store.openCreateModal();
    fixture.detectChanges();

    const panelsBefore = fixture.nativeElement.querySelectorAll('.modal-panel').length;
    const previewButtons = Array.from(
      fixture.nativeElement.querySelectorAll('.create-cosmetics-preview') as NodeListOf<HTMLButtonElement>,
    );

    previewButtons[1].click();
    fixture.detectChanges();

    const spoiler = fixture.nativeElement.querySelector('app-create-sleeve-spoiler') as HTMLElement | null;
    const sleeveButtons = spoiler?.querySelectorAll('.create-sleeve-option') as NodeListOf<HTMLButtonElement>;
    const nextSleeve = SLEEVE_OPTIONS.find((sleeve) => sleeve.path !== '/assets/images/sleeves/facedown_card.jpg');

    expect(spoiler).not.toBeNull();
    expect(fixture.nativeElement.querySelector('.create-deck-form')).toBeNull();
    expect(sleeveButtons.length).toBe(1);
    expect(fixture.nativeElement.querySelectorAll('.modal-panel').length).toBe(panelsBefore);
    expect(nextSleeve).toBeDefined();
    expect(fixture.nativeElement.querySelector('.create-sleeve-tier-tabs')).not.toBeNull();

    const initialActionButtons = Array.from(
      fixture.nativeElement.querySelectorAll('.cosmetic-selection-modal .primary-button') as NodeListOf<HTMLButtonElement>,
    );
    expect(initialActionButtons.map((button) => button.textContent?.trim())).toEqual(['Save']);
    expect(initialActionButtons[0].disabled).toBe(true);

    const sleeveTabs = Array.from(
      fixture.nativeElement.querySelectorAll('.create-sleeve-tier-tabs [role="tab"]') as NodeListOf<HTMLButtonElement>,
    );
    sleeveTabs[1].click();
    fixture.detectChanges();

    Array.from(fixture.nativeElement.querySelectorAll('.create-sleeve-option') as NodeListOf<HTMLButtonElement>)
      .find((button) => button.querySelector('img')?.getAttribute('src') === nextSleeve?.path)
      ?.click();
    fixture.detectChanges();

    const selectedButton = Array.from(
      fixture.nativeElement.querySelectorAll('.create-sleeve-option') as NodeListOf<HTMLButtonElement>,
    ).find((button) => button.querySelector('img')?.getAttribute('src') === nextSleeve?.path);
    const actionButtons = Array.from(
      fixture.nativeElement.querySelectorAll('.cosmetic-selection-modal .primary-button') as NodeListOf<HTMLButtonElement>,
    );

    expect(selectedButton?.classList.contains('is-selected')).toBe(true);
    expect(fixture.nativeElement.querySelector('.modal-back-button app-back-button, app-back-button.modal-back-button')).not.toBeNull();
    expect(actionButtons.map((button) => button.textContent?.trim())).toEqual(['Save']);
    expect(actionButtons[0].disabled).toBe(false);

    actionButtons[0].click();
    fixture.detectChanges();

    const savedSleevePreview = fixture.nativeElement.querySelector('.create-cosmetics-preview-image--sleeve') as HTMLImageElement | null;
    expect(fixture.nativeElement.querySelector('app-create-sleeve-spoiler')).toBeNull();
    expect(fixture.nativeElement.querySelector('.create-deck-form')).not.toBeNull();
    expect(savedSleevePreview?.getAttribute('src')).toBe(nextSleeve?.path);
  });

  it('returns from the sleeve selector without applying draft changes when using Back', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.formats.set([
      { id: 'commander', name: 'Commander', minCards: 100, maxCards: 100, hasCommander: true },
    ]);
    fixture.componentInstance.store.newDeckFormatId = 'commander';
    fixture.componentInstance.store.openCreateModal();
    fixture.detectChanges();

    const previewButtons = Array.from(
      fixture.nativeElement.querySelectorAll('.create-cosmetics-preview') as NodeListOf<HTMLButtonElement>,
    );
    const nextSleeve = SLEEVE_OPTIONS.find((sleeve) => sleeve.path !== '/assets/images/sleeves/facedown_card.jpg');

    previewButtons[1].click();
    fixture.detectChanges();

    const sleeveTabs = Array.from(
      fixture.nativeElement.querySelectorAll('.create-sleeve-tier-tabs [role="tab"]') as NodeListOf<HTMLButtonElement>,
    );
    sleeveTabs[1].click();
    fixture.detectChanges();

    Array.from(
      fixture.nativeElement.querySelectorAll('.create-sleeve-option') as NodeListOf<HTMLButtonElement>,
    )
      .find((button) => button.querySelector('img')?.getAttribute('src') === nextSleeve?.path)
      ?.click();
    fixture.detectChanges();

    const backButton = fixture.nativeElement.querySelector('.modal-back-button button') as HTMLButtonElement | null;

    backButton?.click();
    fixture.detectChanges();

    const sleevePreview = fixture.nativeElement.querySelector('.create-cosmetics-preview-image--sleeve') as HTMLImageElement | null;
    expect(fixture.nativeElement.querySelector('app-create-sleeve-spoiler')).toBeNull();
    expect(sleevePreview?.getAttribute('src')).toBe('/assets/images/sleeves/facedown_card.jpg');
  });

  it('replaces the create form with the playmat selector and applies the selected playmat to the deck draft', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.formats.set([
      { id: 'commander', name: 'Commander', minCards: 100, maxCards: 100, hasCommander: true },
    ]);
    fixture.componentInstance.store.newDeckFormatId = 'commander';
    fixture.componentInstance.store.openCreateModal();
    fixture.detectChanges();

    const previewButtons = Array.from(
      fixture.nativeElement.querySelectorAll('.create-cosmetics-preview') as NodeListOf<HTMLButtonElement>,
    );

    previewButtons[0].click();
    fixture.detectChanges();

    const spoiler = fixture.nativeElement.querySelector('app-create-playmat-spoiler') as HTMLElement | null;
    const playmatButtons = spoiler?.querySelectorAll('.create-playmat-option') as NodeListOf<HTMLButtonElement>;
    const freePlaymats = PLAYMAT_OPTIONS.filter((playmat) => !playmat.premium);
    const nextPlaymat = freePlaymats.find((playmat) => playmat.path !== '/assets/images/playmat/free_0.webp');

    expect(spoiler).not.toBeNull();
    expect(fixture.nativeElement.querySelector('app-create-sleeve-spoiler')).toBeNull();
    expect(fixture.nativeElement.querySelector('.create-deck-form')).toBeNull();
    expect(playmatButtons.length).toBe(freePlaymats.length);
    expect(nextPlaymat).toBeDefined();
    expect(fixture.nativeElement.querySelector('.create-playmat-tier-tabs')).not.toBeNull();

    const initialActionButtons = Array.from(
      fixture.nativeElement.querySelectorAll('.cosmetic-selection-modal .primary-button') as NodeListOf<HTMLButtonElement>,
    );
    expect(initialActionButtons.map((button) => button.textContent?.trim())).toEqual(['Save']);
    expect(initialActionButtons[0].disabled).toBe(true);

    Array.from(playmatButtons)
      .find((button) => button.querySelector('img')?.getAttribute('src') === nextPlaymat?.path)
      ?.click();
    fixture.detectChanges();

    const selectedButton = Array.from(
      fixture.nativeElement.querySelectorAll('.create-playmat-option') as NodeListOf<HTMLButtonElement>,
    ).find((button) => button.querySelector('img')?.getAttribute('src') === nextPlaymat?.path);
    const actionButtons = Array.from(
      fixture.nativeElement.querySelectorAll('.cosmetic-selection-modal .primary-button') as NodeListOf<HTMLButtonElement>,
    );

    expect(selectedButton?.classList.contains('is-selected')).toBe(true);
    expect(fixture.nativeElement.querySelector('.modal-back-button app-back-button, app-back-button.modal-back-button')).not.toBeNull();
    expect(actionButtons[0].disabled).toBe(false);

    actionButtons[0].click();
    fixture.detectChanges();

    const savedPlaymatPreview = fixture.nativeElement.querySelector('.create-cosmetics-preview-image--playmat') as HTMLImageElement | null;
    expect(fixture.nativeElement.querySelector('app-create-playmat-spoiler')).toBeNull();
    expect(fixture.nativeElement.querySelector('.create-deck-form')).not.toBeNull();
    expect(savedPlaymatPreview?.getAttribute('src')).toBe(nextPlaymat?.path);
  });

  it('does not render the cosmetics action when the create flow is locked', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.openCreateModal();
    fixture.componentInstance.store.createFormLocked.set(true);
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('.create-cosmetics-row')).toBeNull();
    expect(fixture.nativeElement.querySelector('app-create-sleeve-spoiler')).toBeNull();
    expect(fixture.nativeElement.querySelector('app-create-playmat-spoiler')).toBeNull();
  });

  it('creates an empty deck without importing and navigates directly to it', async () => {
    const router = TestBed.inject(Router);
    const navigate = vi.spyOn(router, 'navigate').mockResolvedValue(true);
    const decksApi = TestBed.inject(DecksApi);
    const importDecklist = vi.spyOn(decksApi, 'importDecklist');
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.openCreateModal();
    fixture.componentInstance.store.newDeckName = 'Empty Deck';
    fixture.componentInstance.store.setNewDeckCreateEmpty(true);
    await fixture.componentInstance.store.create();

    expect(importDecklist).not.toHaveBeenCalled();
    expect(fixture.componentInstance.store.createModalOpen()).toBe(false);
    expect(fixture.componentInstance.store.createSuccessModalOpen()).toBe(false);
    expect(navigate).toHaveBeenCalledWith(['/decks', 'saved-deck-slug']);
  });

  it('sends the raw create-deck decklist and keeps both explicit selected commanders', async () => {
    const decksApi = TestBed.inject(DecksApi);
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.newDeckName = 'Partners';
    fixture.componentInstance.store.selectedCommanders.set([commanderCard(), secondCommanderCard()]);
    fixture.componentInstance.store.createdDecklist = `Commanders (2)
1 Birgi, God of Storytelling // Harnfel, Horn of Bounty
1 Krark, the Thumbless

Creatures (1)
1 Ragavan, Nimble Pilferer`;

    await fixture.componentInstance.store.create();

    expect(decksApi.importDecklist).toHaveBeenCalledWith(
      'saved-deck',
      `Commanders (2)
1 Birgi, God of Storytelling // Harnfel, Horn of Bounty
1 Krark, the Thumbless

Creatures (1)
1 Ragavan, Nimble Pilferer`,
      { commanderScryfallIds: ['card-atraxa', 'card-silas'] },
    );
  });

  it('sends a single explicit selected commander when the create-deck decklist includes it', async () => {
    const decksApi = TestBed.inject(DecksApi);
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.newDeckName = 'Single Commander';
    fixture.componentInstance.store.selectedCommanders.set([commanderCard()]);
    fixture.componentInstance.store.createdDecklist = `Deck
1 Atraxa, Praetors' Voice
99 Island`;

    await fixture.componentInstance.store.create();

    expect(decksApi.importDecklist).toHaveBeenCalledWith(
      'saved-deck',
      `Deck
1 Atraxa, Praetors' Voice
99 Island`,
      { commanderScryfallIds: ['card-atraxa'] },
    );
  });

  it('shows the saved deck confirmation when closing a completed create flow with missing cards', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.openCreateModal();
    fixture.componentInstance.store.createdDeck.set(savedDeck());
    fixture.componentInstance.store.createdMissing.set(['Missing Spell']);
    fixture.componentInstance.store.createFormLocked.set(true);
    fixture.componentInstance.store.submitCreateModal();

    expect(fixture.componentInstance.store.createModalOpen()).toBe(false);
    expect(fixture.componentInstance.store.createSuccessModalOpen()).toBe(true);
  });

  it('allows creating a commander deck without a local commander section when the decklist is present', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.openCreateModal();
    fixture.componentInstance.store.newDeckName = 'Inference Deck';
    fixture.componentInstance.store.createdDecklist = `1 Muldrotha, the Gravetide
99 Island`;

    expect(fixture.componentInstance.store.isCreatePrimaryDisabled()).toBe(false);
  });

  it('loads raw decklist files into the create flow', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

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

    fixture.componentInstance.store.loadCreatedDeckFile({ target: input } as unknown as Event);

    expect(fixture.componentInstance.store.createdDecklist).toBe('About\nName Imported\n1 Arcane Signet');
    expect(fixture.componentInstance.store.createdDeckFileLoading()).toBe(false);
    expect(input.value).toBe('');
  });

  it('shows loading while a decklist file is being read', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    interface PendingFileReader {
      result: string | ArrayBuffer | null;
      onload: ((this: FileReader, ev: ProgressEvent<FileReader>) => unknown) | null;
      onerror: ((this: FileReader, ev: ProgressEvent<FileReader>) => unknown) | null;
      readAsText(): void;
    }

    const pendingReaders: PendingFileReader[] = [];
    class MockPendingFileReader implements PendingFileReader {
      result: string | ArrayBuffer | null = null;
      onload: ((this: FileReader, ev: ProgressEvent<FileReader>) => unknown) | null = null;
      onerror: ((this: FileReader, ev: ProgressEvent<FileReader>) => unknown) | null = null;

      constructor() {
        pendingReaders.push(this);
      }

      readAsText(): void {
        this.result = '1 Arcane Signet';
      }
    }

    vi.stubGlobal('FileReader', MockPendingFileReader);
    const input = document.createElement('input');
    Object.defineProperty(input, 'files', {
      value: [new File(['deck'], 'deck.dec', { type: 'text/plain' })],
    });

    fixture.componentInstance.store.loadCreatedDeckFile({ target: input } as unknown as Event);

    expect(fixture.componentInstance.store.createdDeckFileLoading()).toBe(true);

    const reader = pendingReaders[0];
    expect(reader).toBeDefined();
    reader?.onload?.call(reader as unknown as FileReader, {} as ProgressEvent<FileReader>);

    expect(fixture.componentInstance.store.createdDeckFileLoading()).toBe(false);
    expect(fixture.componentInstance.store.createdDecklist).toBe('1 Arcane Signet');
  });

  it('accepts .dec files in the create-flow import input', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.componentInstance.store.openCreateModal();
    fixture.detectChanges();

    const input = fixture.nativeElement.querySelector('input[type="file"]');

    expect(input).not.toBeNull();
    expect(input.getAttribute('accept')).toContain('.dec');
  });

  it('shows the commander preview when hovering the commander card body in the create modal', async () => {
    vi.useFakeTimers();
    try {
      const fixture = TestBed.createComponent(DeckListComponent);
      fixture.detectChanges();
      await fixture.whenStable();

      fixture.componentInstance.store.formats.set([
        { id: 'commander', name: 'Commander', minCards: 100, maxCards: 100, hasCommander: true },
      ]);
      fixture.componentInstance.store.newDeckFormatId = 'commander';
      fixture.componentInstance.store.openCreateModal();
      fixture.componentInstance.store.selectedCommanders.set([commanderCard()]);
      fixture.detectChanges();

      const hoverTarget = fixture.nativeElement.querySelector('.commander-preview-body') as HTMLElement | null;
      expect(hoverTarget).not.toBeNull();

      hoverTarget!.dispatchEvent(new MouseEvent('mouseenter', {
        bubbles: true,
        clientX: 160,
        clientY: 220,
      }));
      vi.advanceTimersByTime(300);

      expect(fixture.componentInstance.commanderHoverPreview()?.imageUrl).toBe('https://cards.test/atraxa.jpg');
    } finally {
      vi.useRealTimers();
    }
  });

  it('keeps the commander preview anchored to the card image center instead of the mouse position', () => {
    vi.useFakeTimers();
    try {
      const fixture = TestBed.createComponent(DeckListComponent);
      const component = fixture.componentInstance;
      const anchor = document.createElement('span');
      anchor.className = 'commander-preview-image';
      vi.spyOn(anchor, 'getBoundingClientRect').mockReturnValue({
        x: 100,
        y: 140,
        width: 88,
        height: 124,
        top: 140,
        right: 188,
        bottom: 264,
        left: 100,
        toJSON: () => ({}),
      });

      component.scheduleCommanderPreview({
        currentTarget: anchor,
        clientX: 110,
        clientY: 150,
      } as unknown as MouseEvent, 'https://cards.test/atraxa.jpg');
      vi.advanceTimersByTime(300);
      const initialPreview = component.commanderHoverPreview();

      component.moveCommanderPreview({
        currentTarget: anchor,
        clientX: 1000,
        clientY: 20,
      } as unknown as MouseEvent);
      const movedPreview = component.commanderHoverPreview();

      expect(initialPreview).not.toBeNull();
      expect(movedPreview).not.toBeNull();
      expect(movedPreview?.x).toBe(initialPreview?.x);
      expect(movedPreview?.y).toBe(initialPreview?.y);
    } finally {
      vi.useRealTimers();
    }
  });

  it('does not render a tooltip when commander search is disabled because two commanders are already selected', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.formats.set([
      { id: 'commander', name: 'Commander', minCards: 100, maxCards: 100, hasCommander: true },
    ]);
    fixture.componentInstance.store.newDeckFormatId = 'commander';
    fixture.componentInstance.store.openCreateModal();
    fixture.componentInstance.store.selectedCommanders.set([commanderCard(), secondCommanderCard()]);
    fixture.detectChanges();

    const shell = fixture.nativeElement.querySelector('.commander-autocomplete-shell') as HTMLElement | null;
    const tooltip = fixture.nativeElement.querySelector('.commander-autocomplete-shell')?.closest('app-tooltip') as HTMLElement | null;
    expect(shell).not.toBeNull();
    expect(tooltip).toBeNull();
    expect(fixture.nativeElement.querySelector('.commander-count-hint')).toBeNull();
    expect(fixture.nativeElement.textContent).not.toContain("You already have 2 commanders. You can't add more.");
    expect(shell?.classList.contains('commander-autocomplete-shell-disabled')).toBe(true);
  });

  it('hides the commander preview when clicking outside the commander card', () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    const component = fixture.componentInstance;
    component.commanderHoverPreview.set({ imageUrl: 'https://cards.test/atraxa.jpg', x: 100, y: 100 });

    const outsideTarget = document.createElement('button');
    component.onDocumentPointerDown({ target: outsideTarget } as unknown as PointerEvent);

    expect(component.commanderHoverPreview()).toBeNull();
  });

  it('hides the commander preview when removing a commander', () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    const component = fixture.componentInstance;
    component.store.selectedCommanders.set([commanderCard()]);
    component.commanderHoverPreview.set({ imageUrl: 'https://cards.test/atraxa.jpg', x: 100, y: 100 });

    component.removeCommander('card-atraxa');

    expect(component.commanderHoverPreview()).toBeNull();
    expect(component.store.selectedCommanders()).toEqual([]);
  });

  it('hides the commander preview when submitting the create modal', () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    const component = fixture.componentInstance;
    vi.spyOn(component.store, 'submitCreateModal').mockImplementation(() => undefined);
    component.commanderHoverPreview.set({ imageUrl: 'https://cards.test/atraxa.jpg', x: 100, y: 100 });

    component.submitCreateModal();

    expect(component.commanderHoverPreview()).toBeNull();
    expect(component.store.submitCreateModal).toHaveBeenCalledOnce();
  });

  it('hides the commander preview when cancelling the create flow', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    const component = fixture.componentInstance;
    vi.spyOn(component.store, 'cancelCreateFlow').mockResolvedValue(undefined);
    component.commanderHoverPreview.set({ imageUrl: 'https://cards.test/atraxa.jpg', x: 100, y: 100 });

    await component.cancelCreateFlow();

    expect(component.commanderHoverPreview()).toBeNull();
    expect(component.store.cancelCreateFlow).toHaveBeenCalledOnce();
  });

  it('replaces the create form with a single import warning when cards are missing', async () => {
    const fixture = TestBed.createComponent(DeckListComponent);
    fixture.detectChanges();
    await fixture.whenStable();

    fixture.componentInstance.store.openCreateModal();
    fixture.componentInstance.store.createdImportMessage.set('89 parsed cards, 99 imported, 1 missing.');
    fixture.componentInstance.store.createdMissing.set(['Unholy Annex/Ritual Chamber']);
    fixture.componentInstance.store.createFormLocked.set(true);
    fixture.detectChanges();

    const text = fixture.nativeElement.textContent as string;
    expect(fixture.componentInstance.store.createModalTitle()).toBe('Warning');
    expect(text).toContain('89 parsed cards, 99 imported, 1 missing.');
    expect(text).toContain('Missing cards');
    expect(text).toContain('Unholy Annex/Ritual Chamber');
    expect(text).toContain('Accept');
    expect(text).not.toContain('Deck name');
    expect(text).not.toContain('Format');
    expect(text).not.toContain('Visibility');
    expect(text).not.toContain('Commander');
    expect(text).not.toContain('Import decklist');
    expect(fixture.nativeElement.querySelectorAll('.create-import-result')).toHaveLength(1);
  });
});

function savedDeck(overrides: Partial<Deck> = {}): Deck {
  return {
    id: 'saved-deck',
    slug: 'saved-deck-slug',
    name: 'Saved Deck',
    format: 'commander',
    folderId: null,
    commanders: [],
    ...overrides,
  };
}

function savedFolder(overrides: Partial<DeckFolder> = {}): DeckFolder {
  return {
    id: 'saved-folder',
    name: 'Saved Folder',
    visibility: 'private',
    ...overrides,
  };
}

function commanderCard(): Card {
  return {
    id: 'card-atraxa',
    scryfallId: 'card-atraxa',
    name: "Atraxa, Praetors' Voice",
    manaCost: '{1}{G}{W}{U}{B}',
    typeLine: 'Legendary Creature',
    oracleText: 'Flying, vigilance, deathtouch, lifelink',
    colors: ['G', 'W', 'U', 'B'],
    colorIdentity: ['G', 'W', 'U', 'B'],
    legalities: { commander: 'legal' },
    imageUris: { normal: 'https://cards.test/atraxa.jpg', art_crop: 'https://cards.test/atraxa-art.jpg' },
    layout: 'normal',
    commanderLegal: true,
    set: 'cmm',
    collectorNumber: '1',
  };
}

function secondCommanderCard(): Card {
  return {
    id: 'card-silas',
    scryfallId: 'card-silas',
    name: 'Silas Renn, Seeker Adept',
    manaCost: '{1}{U}{B}',
    typeLine: 'Legendary Creature',
    oracleText: 'Deathtouch',
    colors: ['U', 'B'],
    colorIdentity: ['U', 'B'],
    legalities: { commander: 'legal' },
    imageUris: { normal: 'https://cards.test/silas.jpg', art_crop: 'https://cards.test/silas-art.jpg' },
    layout: 'normal',
    commanderLegal: true,
    set: 'c16',
    collectorNumber: '1',
  };
}
