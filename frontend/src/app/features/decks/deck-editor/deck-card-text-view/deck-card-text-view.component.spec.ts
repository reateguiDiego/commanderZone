import { importProvidersFrom, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ArrowLeft, Ban, BarChart3, Bell, Biohazard, BookmarkPlus, Bug, Building2, Camera, Check, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Circle, CircleHelp, CircleQuestionMark, CircleUserRound, Copy, Crown, Dices, DoorOpen, EllipsisVertical, Eye, EyeOff, FileDown, FileUp, Flag, FlaskConical, Folder, FolderPlus, Ghost, Gift, Globe, Hammer, Heart, HeartHandshake, History, Image, Info, KeyRound, Layers3, LayoutGrid, Library, Link, Link2Off, List, LoaderCircle, Lock, LogIn, LogOut, LucideAngularModule, MapPin, Maximize2, Menu, MessageCircle, MessageSquare, Minus, MoonStar, MoreVertical, MoveDown, MoveUp, Palette, Pencil, Play, Plus, Radiation, RefreshCcw, Repeat, RotateCcw, RotateCw, Save, ScrollText, Search, SearchX, Send, Settings, ShieldAlert, ShieldCheck, Shuffle, Skull, SlidersHorizontal, Sparkles, Square, Sun, Swords, TabletSmartphone, Tickets, Trash, Trash2, TriangleAlert, Trophy, Unlink2, Upload, UserPlus, UserRoundX, Users, Vote, Zap } from 'lucide-angular';
import { Card } from '../../../../core/models/card.model';
import { DeckCard } from '../../../../core/models/deck.model';
import { DeckEditorStore } from '../../data-access/deck-editor.store';
import { DECK_VIEW_STORE } from '../deck-view-store.token';
import { DeckCardTextViewComponent } from './deck-card-text-view.component';

describe('DeckCardTextViewComponent', () => {
  async function setup(store = storeStub()) {
    await TestBed.configureTestingModule({
      imports: [DeckCardTextViewComponent],
      providers: [
        importProvidersFrom(LucideAngularModule.pick({ ArrowLeft, Ban, BarChart3, Bell, Biohazard, BookmarkPlus, Bug, Building2, Camera, Check, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Circle, CircleHelp, CircleQuestionMark, CircleUserRound, Copy, Crown, Dices, DoorOpen, EllipsisVertical, Eye, EyeOff, FileDown, FileUp, Flag, FlaskConical, Folder, FolderPlus, Ghost, Gift, Globe, Hammer, Heart, HeartHandshake, History, Image, Info, KeyRound, Layers3, LayoutGrid, Library, Link, Link2Off, List, LoaderCircle, Lock, LogIn, LogOut, MapPin, Maximize2, Menu, MessageCircle, MessageSquare, Minus, MoonStar, MoreVertical, MoveDown, MoveUp, Palette, Pencil, Play, Plus, Radiation, RefreshCcw, Repeat, RotateCcw, RotateCw, Save, ScrollText, Search, SearchX, Send, Settings, ShieldAlert, ShieldCheck, Shuffle, Skull, SlidersHorizontal, Sparkles, Square, Sun, Swords, TabletSmartphone, Tickets, Trash, Trash2, TriangleAlert, Trophy, Unlink2, Upload, UserPlus, UserRoundX, Users, Vote, Zap })),
        { provide: DECK_VIEW_STORE, useValue: store },
        { provide: DeckEditorStore, useValue: store },
      ],
    }).compileComponents();

    return TestBed.createComponent(DeckCardTextViewComponent);
  }

  it('renders grouped card rows', async () => {
    const fixture = await setup();
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Tierras');
    expect(fixture.nativeElement.textContent).toContain('Command Tower');
  });

  it('renders the game changer icon next to a game changer card name', async () => {
    const store = storeStub({
      entry: {
        id: 'deck-card-1',
        quantity: 1,
        section: 'main',
        card: { ...card(), isGameChanger: true },
      },
    });
    const fixture = await setup(store);
    fixture.detectChanges();

    const icon = fixture.nativeElement.querySelector('.deck-card-name app-game-changer-icon img.game-changer-icon') as HTMLImageElement | null;

    expect(icon).not.toBeNull();
    expect(icon?.getAttribute('src')).toBe('assets/icons/card-types/game-changers.png');
    expect(icon?.getAttribute('alt')).toBe('Game Changer');
    expect(icon?.getAttribute('alt')).toBe('Game Changer');
  });

  it('renders the group toggle and card type icon before the category title and count', async () => {
    const fixture = await setup();
    fixture.detectChanges();

    const toggle = fixture.nativeElement.querySelector('.deck-group-toggle') as HTMLButtonElement | null;
    const firstChild = toggle?.firstElementChild;
    const secondChild = firstChild?.nextElementSibling;
    const thirdChild = secondChild?.nextElementSibling;

    expect(firstChild?.tagName.toLowerCase()).toBe('lucide-icon');
    expect(secondChild?.classList.contains('deck-group-type-icon')).toBe(true);
    expect(thirdChild?.classList.contains('deck-group-title')).toBe(true);
    expect(thirdChild?.textContent?.replace(/\s+/g, ' ').trim()).toContain('Tierras (1)');
  });

  it('renders the commander card type icon in the commander toggle', async () => {
    const fixture = await setup(storeStub({ groupId: 'commander', groupTitle: 'Comandante', groupCards: [] }));
    fixture.detectChanges();

    const icon = fixture.nativeElement.querySelector('.deck-group-toggle .deck-group-type-icon') as HTMLElement | null;

    expect(icon?.classList).toContain('ms-commander');
  });

  it('does not render commander color identity when no commander identity exists', async () => {
    const fixture = await setup(storeStub({ groupId: 'commander', groupTitle: 'Comandante', groupCards: [] }));
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;

    expect(element.querySelector('.commander-colors')).toBeNull();
    expect(element.textContent).not.toContain('shared.text.colorless');
  });

  it('renders generic mana for a colorless commander identity', async () => {
    const fixture = await setup(storeStub({
      groupId: 'commander',
      groupTitle: 'Comandante',
      groupCards: [],
      deckColorIdentitySymbols: ['1'],
    }));
    fixture.detectChanges();

    expect((fixture.nativeElement as HTMLElement).querySelector('.commander-colors .ms-1')).not.toBeNull();
  });

  it('flips card faces from text rows without opening the card menu', async () => {
    const store = storeStub({ hasAlternateFace: true });
    const fixture = await setup(store);
    fixture.detectChanges();

    const button = fixture.nativeElement.querySelector('.face-toggle-button') as HTMLButtonElement;
    const cardEntry = store.cardColumns()[0]?.groups[0]?.cards[0];

    button.click();

    expect(cardEntry).toBeDefined();
    expect(store.toggleCardFace).toHaveBeenCalledWith(expect.any(MouseEvent), cardEntry?.card);
    expect(store.toggleCardMenu).not.toHaveBeenCalled();
  });

  it('still flips after the button pointerdown isolation runs first', async () => {
    const store = storeStub({ hasAlternateFace: true });
    const fixture = await setup(store);
    fixture.detectChanges();

    const button = fixture.nativeElement.querySelector('.face-toggle-button') as HTMLButtonElement;
    const cardEntry = store.cardColumns()[0]?.groups[0]?.cards[0];

    button.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, pointerType: 'mouse' }));
    button.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }));

    expect(cardEntry).toBeDefined();
    expect(store.toggleCardFace).toHaveBeenCalledWith(expect.any(MouseEvent), cardEntry?.card);
  });

  it('keeps front-face text metadata when a double-faced card is flipped', async () => {
    const store = storeStub({
      hasAlternateFace: true,
      entry: {
        id: 'deck-card-mdfc',
        quantity: 1,
        section: 'main',
        card: {
          id: 'card-mdfc',
          scryfallId: 'card-mdfc',
          name: 'Bala Ged Recovery // Bala Ged Sanctuary',
          manaCost: null,
          typeLine: 'Sorcery // Land',
          oracleText: null,
          colors: ['G'],
          colorIdentity: ['G'],
          legalities: {},
          imageUris: {},
          layout: 'modal_dfc',
          commanderLegal: true,
          set: null,
          collectorNumber: null,
          cardFaces: [
            {
              name: 'Bala Ged Recovery',
              manaCost: '{2}{G}',
              typeLine: 'Sorcery',
              oracleText: null,
              power: null,
              toughness: null,
              loyalty: null,
              colors: ['G'],
              imageUris: { normal: '/cards/bala-ged-recovery.jpg' },
            },
            {
              name: 'Bala Ged Sanctuary',
              manaCost: null,
              typeLine: 'Land',
              oracleText: null,
              power: null,
              toughness: null,
              loyalty: null,
              colors: [],
              imageUris: { normal: '/cards/bala-ged-sanctuary.jpg' },
            },
          ],
        },
      },
      displayCardTypeLine: () => 'Land',
      displayCardManaCost: () => null,
      shouldShowManaCost: () => false,
    });
    const fixture = await setup(store);
    fixture.detectChanges();

    const row = fixture.nativeElement.querySelector('.deck-card-row') as HTMLElement;
    const cardEntry = store.cardColumns()[0]?.groups[0]?.cards[0];

    expect(cardEntry).toBeDefined();

    expect(row.textContent).toContain('Bala Ged Recovery // Bala Ged Sanctuary');
    expect(row.textContent).toContain('Sorcery');
    expect(row.textContent).not.toContain('Land');
    expect(fixture.componentInstance.displayRowManaCost(cardEntry!.card)).toBe('{2}{G}');
    expect(fixture.componentInstance.shouldShowRowManaCost(cardEntry!.card)).toBe(true);
  });

  it('suppresses contextmenu interactions from the text-row face toggle', async () => {
    const store = storeStub({ hasAlternateFace: true });
    const fixture = await setup(store);
    const parentContextMenuSpy = vi.fn();
    fixture.nativeElement.addEventListener('contextmenu', parentContextMenuSpy);
    fixture.detectChanges();

    const button = fixture.nativeElement.querySelector('.face-toggle-button') as HTMLButtonElement;
    const event = new MouseEvent('contextmenu', { bubbles: true, cancelable: true });
    button.dispatchEvent(event);

    expect(parentContextMenuSpy).not.toHaveBeenCalled();
    expect(event.defaultPrevented).toBe(true);
    expect(store.toggleCardMenu).not.toHaveBeenCalled();
  });

  it('keeps the row highlighted while its contextual menu is open', async () => {
    const store = storeStub({ cardMenuEntryId: 'deck-card-1' });
    const fixture = await setup(store);
    fixture.detectChanges();

    const row = fixture.nativeElement.querySelector('.deck-card-row') as HTMLElement | null;

    expect(row?.classList.contains('deck-card-row--menu-open')).toBe(true);

    store.cardMenu.set(null);
    fixture.detectChanges();

    expect(row?.classList.contains('deck-card-row--menu-open')).toBe(false);
  });

  it('hides the preview without resetting double-faced cards after hover', async () => {
    const store = storeStub({ hasAlternateFace: true });
    const fixture = await setup(store);
    fixture.detectChanges();

    const row = fixture.nativeElement.querySelector('.deck-card-row') as HTMLElement;
    const cardEntry = store.cardColumns()[0]?.groups[0]?.cards[0];

    row.dispatchEvent(new Event('pointerleave'));

    expect(cardEntry).toBeDefined();
    expect(store.hideCardPreview).toHaveBeenCalledOnce();
    expect(store.resetCardFace).not.toHaveBeenCalled();
  });
});

function storeStub(options: {
  hasAlternateFace?: boolean;
  entry?: DeckCard;
  cardMenuEntryId?: string | null;
  displayCardTypeLine?: (value: Card) => string | null;
  displayCardManaCost?: (value: Card) => string | null;
  shouldShowManaCost?: (value: Card) => boolean;
  groupId?: string;
  groupTitle?: string;
  groupCards?: DeckCard[];
  deckColorIdentitySymbols?: readonly string[];
} = {}) {
  const entry: DeckCard = options.entry ?? { id: 'deck-card-1', quantity: 1, section: 'main', card: card() };
  const groupCards = options.groupCards ?? [entry];

  return {
    cardGroups: signal([{
        id: options.groupId ?? 'land',
        title: options.groupTitle ?? 'Tierras',
        quantity: groupCards.length,
        cards: groupCards,
    }]),
    cardMenu: signal(options.cardMenuEntryId ? { entryId: options.cardMenuEntryId, top: 0, left: 0, amount: 1, showImagePreview: false } : null),
    isGroupCollapsed: () => false,
    toggleGroup: vi.fn(),
    showCardPreview: vi.fn(),
    moveCardPreview: vi.fn(),
    hideCardPreview: vi.fn(),
    toggleCardMenu: vi.fn(),
    displayCardName: (value: Card) => value.name,
    displayCardListName: (value: Card) => value.name,
    deckColorIdentitySymbols: () => options.deckColorIdentitySymbols ?? [],
    displayCardManaCost: options.displayCardManaCost ?? ((value: Card) => value.manaCost),
    hasAlternateFace: () => options.hasAlternateFace ?? false,
    isFaceFlipped: () => false,
    toggleCardFace: vi.fn(),
    resetCardFace: vi.fn(),
    isCardInvalidForDeck: () => false,
    invalidCardMessage: () => '',
    displayCardTypeLine: options.displayCardTypeLine ?? ((value: Card) => value.typeLine),
    shouldShowManaCost: options.shouldShowManaCost ?? (() => false),
    setCardMenuAmount: vi.fn(),
    addCardCopy: vi.fn(),
    removeCardCopy: vi.fn(),
    moveCardToSection: vi.fn(),
  };
}

function card(): Card {
  return {
    id: 'card-1',
    scryfallId: 'scryfall-1',
    name: 'Command Tower',
    manaCost: null,
    typeLine: 'Land',
    oracleText: null,
    colors: [],
    colorIdentity: [],
    legalities: {},
    imageUris: {},
    layout: 'normal',
    commanderLegal: true,
    set: null,
    collectorNumber: null,
  };
}
