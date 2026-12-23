import { importProvidersFrom } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { ArrowLeft, Ban, BarChart3, Bell, Biohazard, BookmarkPlus, Bug, Building2, Camera, Check, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Circle, CircleHelp, CircleQuestionMark, CircleUserRound, Copy, Crown, Dices, DoorOpen, EllipsisVertical, Eye, EyeOff, FileDown, FileUp, Flag, FlaskConical, Folder, FolderPlus, Ghost, Gift, Globe, Hammer, Heart, HeartHandshake, History, Image, Info, KeyRound, Layers3, LayoutGrid, Library, Link, Link2Off, List, LoaderCircle, Lock, LogIn, LogOut, LucideAngularModule, MapPin, Maximize2, Menu, MessageCircle, MessageSquare, Minus, MoonStar, MoreVertical, MoveDown, MoveUp, Palette, Pencil, Play, Plus, Radiation, RefreshCcw, Repeat, RotateCcw, RotateCw, Save, ScrollText, Search, SearchX, Send, Settings, ShieldAlert, ShieldCheck, Shuffle, Skull, SlidersHorizontal, Sparkles, Square, Sun, Swords, TabletSmartphone, Tickets, Trash, Trash2, TriangleAlert, Trophy, Unlink2, Upload, UserPlus, UserRoundX, Users, Vote, X, Zap } from 'lucide-angular';
import { DeckListCardComponent } from './deck-list-card.component';

describe('DeckListCardComponent', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [DeckListCardComponent],
      providers: [
        provideRouter([]),
        importProvidersFrom(LucideAngularModule.pick({ ArrowLeft, Ban, BarChart3, Bell, Biohazard, BookmarkPlus, Bug, Building2, Camera, Check, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Circle, CircleHelp, CircleQuestionMark, CircleUserRound, Copy, Crown, Dices, DoorOpen, EllipsisVertical, Eye, EyeOff, FileDown, FileUp, Flag, FlaskConical, Folder, FolderPlus, Ghost, Gift, Globe, Hammer, Heart, HeartHandshake, History, Image, Info, KeyRound, Layers3, LayoutGrid, Library, Link, Link2Off, List, LoaderCircle, Lock, LogIn, LogOut, MapPin, Maximize2, Menu, MessageCircle, MessageSquare, Minus, MoonStar, MoreVertical, MoveDown, MoveUp, Palette, Pencil, Play, Plus, Radiation, RefreshCcw, Repeat, RotateCcw, RotateCw, Save, ScrollText, Search, SearchX, Send, Settings, ShieldAlert, ShieldCheck, Shuffle, Skull, SlidersHorizontal, Sparkles, Square, Sun, Swords, TabletSmartphone, Tickets, Trash, Trash2, TriangleAlert, Trophy, Unlink2, Upload, UserPlus, UserRoundX, Users, Vote, X, Zap })),
      ],
    }).compileComponents();
  });

  it('renders deck visuals without owner edit actions', () => {
    const fixture = TestBed.createComponent(DeckListCardComponent);
    fixture.componentRef.setInput('deck', {
      id: 'deck-1',
      name: 'Public Deck',
      format: 'commander',
      visibility: 'public',
      folderId: null,
      cards: [],
    });
    fixture.componentRef.setInput('colorIdentity', ['G', 'U']);
    fixture.componentRef.setInput('bracket', { bracket: 3, label: 'Upgraded' });
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;

    expect(element.textContent).toContain('Public Deck');
    expect(element.querySelector('.visibility-pill')?.getAttribute('aria-label')).toBe('Public');
    expect(element.querySelector('app-bracket-label-pill')?.textContent).toContain('Bracket 3');
    expect(element.querySelector('.deck-row-actions')).toBeNull();
    expect(element.querySelector('button')).toBeNull();
  });

  it('hides the bracket for an invalid deck even when a bracket is present', () => {
    const fixture = TestBed.createComponent(DeckListCardComponent);
    fixture.componentRef.setInput('deck', {
      id: 'deck-1',
      name: 'Invalid Deck',
      format: 'commander',
      valid: false,
      visibility: 'public',
      likes: 17,
      copies: 4,
      folderId: null,
      cards: [],
    });
    fixture.componentRef.setInput('bracket', { bracket: 3, label: 'Upgraded' });
    fixture.componentRef.setInput('metricsMode', 'owner');
    fixture.componentRef.setInput('hasIssues', true);
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;

    expect(element.querySelector('.deck-list-row.is-invalid')).not.toBeNull();
    expect(element.querySelector('.bracket-label-pill')).toBeNull();
    expect(element.querySelector('app-deck-visibility-pill')).toBeNull();
    expect(element.querySelector('.deck-card-metrics')).toBeNull();
    expect(element.querySelector('.deck-card-status-label')?.textContent?.trim()).not.toBe('');
  });

  it('does not render commander colors when the deck has no color identity', () => {
    const fixture = TestBed.createComponent(DeckListCardComponent);
    fixture.componentRef.setInput('deck', {
      id: 'deck-1',
      name: 'No Commander Deck',
      format: 'commander',
      visibility: 'private',
      folderId: null,
      cards: [],
    });
    fixture.componentRef.setInput('colorIdentity', []);
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;

    expect(element.querySelector('.deck-commander-colors')).toBeNull();
    expect(element.textContent).not.toContain('shared.text.colorless');
  });

  it('renders a generic mana symbol for a colorless commander identity', () => {
    const fixture = TestBed.createComponent(DeckListCardComponent);
    fixture.componentRef.setInput('deck', {
      id: 'deck-1',
      name: 'Colorless Commander Deck',
      format: 'commander',
      visibility: 'private',
      folderId: null,
      cards: [],
    });
    fixture.componentRef.setInput('colorIdentity', ['1']);
    fixture.detectChanges();

    expect((fixture.nativeElement as HTMLElement).querySelector('.deck-commander-colors .ms-1')).not.toBeNull();
  });

  it('renders a crawlable deck link when a deck href is provided', () => {
    const fixture = TestBed.createComponent(DeckListCardComponent);
    fixture.componentRef.setInput('deck', {
      id: 'deck-1',
      name: 'Public Deck',
      format: 'commander',
      visibility: 'public',
      folderId: null,
      cards: [],
    });
    fixture.componentRef.setInput('deckHref', '/community/decks/public-deck-deck0001/');
    fixture.detectChanges();

    const link = (fixture.nativeElement as HTMLElement).querySelector<HTMLAnchorElement>('a.deck-list-row');

    expect(link).not.toBeNull();
    expect(link?.getAttribute('href')).toBe('/community/decks/public-deck-deck0001/');
    expect((fixture.nativeElement as HTMLElement).querySelector('article.deck-list-row')).toBeNull();
  });

  it('renders owner metrics when requested', () => {
    const fixture = TestBed.createComponent(DeckListCardComponent);
    fixture.componentRef.setInput('deck', {
      id: 'deck-1',
      name: 'Public Deck',
      format: 'commander',
      visibility: 'public',
      folderId: null,
      likes: 17,
      copies: 4,
      cards: [],
    });
    fixture.componentRef.setInput('metricsMode', 'owner');
    fixture.detectChanges();

    const metrics = (fixture.nativeElement as HTMLElement).querySelector('.deck-card-metrics');

    expect(metrics).not.toBeNull();
    expect(metrics?.classList).toContain('owner-metrics');
    expect(metrics?.querySelector('.deck-card-metric-likes')?.getAttribute('aria-label')).toBe('Likes: 17');
    expect(metrics?.querySelector('.deck-card-metric-copies')?.getAttribute('aria-label')).toBe('Copies: 4');
  });

  it('hides owner metrics for private decks without likes or copies', () => {
    const fixture = TestBed.createComponent(DeckListCardComponent);
    fixture.componentRef.setInput('deck', {
      id: 'deck-1',
      name: 'Private Deck',
      format: 'commander',
      visibility: 'private',
      folderId: null,
      likes: 0,
      copies: 0,
      cards: [],
    });
    fixture.componentRef.setInput('metricsMode', 'owner');
    fixture.detectChanges();

    expect((fixture.nativeElement as HTMLElement).querySelector('.deck-card-metrics.owner-metrics')).toBeNull();
  });

  it('emits owner actions from the contextual menu without opening the deck', () => {
    const fixture = TestBed.createComponent(DeckListCardComponent);
    fixture.componentRef.setInput('deck', {
      id: 'deck-1',
      name: 'Private Deck',
      format: 'commander',
      visibility: 'private',
      folderId: null,
      cards: [],
    });
    fixture.componentRef.setInput('showActions', true);
    const openDeck = vi.fn();
    const editDeck = vi.fn();
    const deleteDeck = vi.fn();
    fixture.componentInstance.openDeck.subscribe(openDeck);
    fixture.componentInstance.editDeck.subscribe(editDeck);
    fixture.componentInstance.deleteDeck.subscribe(deleteDeck);
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;
    element.querySelector<HTMLButtonElement>('.deck-card-actions-trigger')?.click();
    fixture.detectChanges();

    const menuItems = Array.from(element.querySelectorAll<HTMLButtonElement>('[role="menuitem"]'));
    expect(menuItems).toHaveLength(3);
    menuItems[0].click();
    fixture.detectChanges();

    expect(editDeck).toHaveBeenCalledTimes(1);
    expect(deleteDeck).not.toHaveBeenCalled();
    expect(openDeck).not.toHaveBeenCalled();
    expect(element.querySelector('[role="menu"]')).toBeNull();

    element.querySelector<HTMLButtonElement>('.deck-card-actions-trigger')?.click();
    fixture.detectChanges();
    element.querySelectorAll<HTMLButtonElement>('[role="menuitem"]')[2].click();

    expect(deleteDeck).toHaveBeenCalledTimes(1);
    expect(openDeck).not.toHaveBeenCalled();
  });
});
