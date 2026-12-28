import { importProvidersFrom, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ArrowLeft, Ban, BarChart3, Bell, Biohazard, BookmarkPlus, Bug, Building2, Camera, Check, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Circle, CircleHelp, CircleQuestionMark, CircleUserRound, Copy, Crown, Dices, DoorOpen, EllipsisVertical, Eye, EyeOff, FileDown, FileUp, Flag, FlaskConical, Folder, FolderPlus, Ghost, Gift, Globe, Hammer, Heart, HeartHandshake, History, Image, Info, KeyRound, Layers3, LayoutGrid, Library, Link, Link2Off, List, LoaderCircle, Lock, LogIn, LogOut, LucideAngularModule, MapPin, Maximize2, Menu, MessageCircle, MessageSquare, Minus, MoonStar, MoreVertical, MoveDown, MoveUp, Palette, Pencil, Play, Plus, Radiation, RefreshCcw, Repeat, RotateCcw, RotateCw, Save, ScrollText, Search, SearchX, Send, Settings, ShieldAlert, ShieldCheck, Shuffle, Skull, SlidersHorizontal, Sparkles, Square, Sun, Swords, TabletSmartphone, Tickets, Trash, Trash2, TriangleAlert, Trophy, Unlink2, Upload, UserPlus, UserRoundX, Users, Vote, X, Zap } from 'lucide-angular';
import { DeckCard } from '../../../../core/models/deck.model';
import { DeckEditorStore } from '../../data-access/deck-editor.store';
import { DeckCardMenuComponent } from './deck-card-menu.component';

describe('DeckCardMenuComponent', () => {
  let fixture: ComponentFixture<DeckCardMenuComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [DeckCardMenuComponent],
      providers: [
        importProvidersFrom(LucideAngularModule.pick({ ArrowLeft, Ban, BarChart3, Bell, Biohazard, BookmarkPlus, Bug, Building2, Camera, Check, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Circle, CircleHelp, CircleQuestionMark, CircleUserRound, Copy, Crown, Dices, DoorOpen, EllipsisVertical, Eye, EyeOff, FileDown, FileUp, Flag, FlaskConical, Folder, FolderPlus, Ghost, Gift, Globe, Hammer, Heart, HeartHandshake, History, Image, Info, KeyRound, Layers3, LayoutGrid, Library, Link, Link2Off, List, LoaderCircle, Lock, LogIn, LogOut, MapPin, Maximize2, Menu, MessageCircle, MessageSquare, Minus, MoonStar, MoreVertical, MoveDown, MoveUp, Palette, Pencil, Play, Plus, Radiation, RefreshCcw, Repeat, RotateCcw, RotateCw, Save, ScrollText, Search, SearchX, Send, Settings, ShieldAlert, ShieldCheck, Shuffle, Skull, SlidersHorizontal, Sparkles, Square, Sun, Swords, TabletSmartphone, Tickets, Trash, Trash2, TriangleAlert, Trophy, Unlink2, Upload, UserPlus, UserRoundX, Users, Vote, X, Zap })),
        { provide: DeckEditorStore, useValue: storeStub() },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(DeckCardMenuComponent);
    fixture.componentRef.setInput('entry', entry());
    fixture.detectChanges();
  });

  it('renders a shared quantity input between copy actions', () => {
    const text = fixture.nativeElement.textContent as string;
    const input = fixture.nativeElement.querySelector('input') as HTMLInputElement | null;

    expect(text).toContain('Add');
    expect(text).toContain('Quantity');
    expect(text).toContain('Remove');
    expect(input?.value).toBe('2');
  });

  it('limits the quantity to two digits and restores an empty input on blur', () => {
    const input = fixture.nativeElement.querySelector('input') as HTMLInputElement;
    const setAmount = vi.mocked(TestBed.inject(DeckEditorStore).setCardMenuAmount);
    expect(input.maxLength).toBe(2);
    input.value = '999';
    input.dispatchEvent(new Event('input'));
    expect(input.value).toBe('99');
    expect(setAmount).toHaveBeenCalledWith(99);
    input.value = '';
    input.dispatchEvent(new Event('input'));
    input.dispatchEvent(new Event('blur'));
    expect(input.value).toBe('1');
    expect(setAmount).toHaveBeenCalledWith(1);
  });

  it('renders the game changer icon next to a game changer card name', () => {
    fixture.componentRef.setInput('entry', entry({ isGameChanger: true }));
    fixture.detectChanges();

    const icon = fixture.nativeElement.querySelector('.card-menu-card-name app-game-changer-icon img.game-changer-icon') as HTMLImageElement | null;

    expect(icon).not.toBeNull();
    expect(icon?.getAttribute('alt')).toBe('Game Changer');
    expect(icon?.getAttribute('alt')).toBe('Game Changer');
  });

  it('opens details for the selected card', () => {
    const button = fixture.nativeElement.querySelector('.details-action') as HTMLButtonElement;
    const openDetails = vi.mocked(TestBed.inject(DeckEditorStore).openCardDetails);

    button.click();

    expect(openDetails).toHaveBeenCalledWith(expect.any(MouseEvent), fixture.componentInstance.entry());
  });
});

function storeStub() {
  return {
    cardMenu: signal({ entryId: 'deck-card-1', top: 10, left: 20, amount: 2, showImagePreview: false }),
    setCardMenuAmount: vi.fn(),
    openCardDetails: vi.fn(),
    addCardCopy: vi.fn(),
    removeCardCopy: vi.fn(),
    moveCardToSection: vi.fn(),
    displayCardImageUrl: vi.fn(),
    displayCardName: (value: DeckCard['card']) => value.name,
  };
}

function entry(cardOverrides: Partial<DeckCard['card']> = {}): DeckCard {
  return {
    id: 'deck-card-1',
    quantity: 1,
    section: 'main',
    card: {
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
      ...cardOverrides,
    },
  };
}
