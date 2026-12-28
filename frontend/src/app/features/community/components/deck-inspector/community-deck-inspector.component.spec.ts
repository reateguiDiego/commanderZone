import { importProvidersFrom } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { BarChart3, ChevronDown, History, Layers3, LucideAngularModule, SearchX, ShieldCheck, Shuffle } from 'lucide-angular';
import { Card } from '../../../../core/models/card.model';
import { CommunityDeckDetail } from '../../../../core/models/community.model';
import { DeckCard, DeckSection } from '../../../../core/models/deck.model';
import { DECK_ANALYSIS_STORE } from '../../../decks/deck-editor/deck-analysis-panel/deck-analysis-store.token';
import { DECK_VIEW_STORE } from '../../../decks/deck-editor/deck-view-store.token';
import { CommunityDeckInspectorComponent } from './community-deck-inspector.component';
import { CommunityDeckViewerStore } from '../deck-viewer/community-deck-viewer.store';

describe('CommunityDeckInspectorComponent', () => {
  it('shows hover card lists for analysis metrics', async () => {
    await TestBed.configureTestingModule({
      imports: [CommunityDeckInspectorComponent],
      providers: [
        provideRouter([]),
        importProvidersFrom(LucideAngularModule.pick({ BarChart3, ChevronDown, History, Layers3, SearchX, ShieldCheck, Shuffle })),
        CommunityDeckViewerStore,
        { provide: DECK_VIEW_STORE, useExisting: CommunityDeckViewerStore },
        { provide: DECK_ANALYSIS_STORE, useExisting: CommunityDeckViewerStore },
      ],
    }).compileComponents();

    TestBed.inject(CommunityDeckViewerStore).setDeck(buildDeckDetail());
    const fixture = TestBed.createComponent(CommunityDeckInspectorComponent);
    fixture.componentRef.setInput('deck', buildDeckDetail());
    fixture.detectChanges();

    const hoverRow = fixture.nativeElement.querySelector('.hoverable-analysis-row') as HTMLElement | null;

    expect(hoverRow).not.toBeNull();

    hoverRow?.dispatchEvent(new MouseEvent('mouseenter', { bubbles: true, clientX: 80, clientY: 120 }));
    fixture.detectChanges();

    const hoverList = fixture.nativeElement.querySelector('.analysis-hover-list') as HTMLElement | null;
    expect(hoverList).not.toBeNull();
    expect(hoverList?.textContent).toContain('Esper Sentinel');

    const advancedAnalysisLink = fixture.nativeElement.querySelector(
      'a[aria-label="Open advanced analysis for this community deck"]',
    ) as HTMLAnchorElement | null;
    expect(advancedAnalysisLink?.getAttribute('href')).toBe('/community/decks/community-deck-slug/analysis');
  });

  it('orders type and utility counts from highest to lowest', async () => {
    await TestBed.configureTestingModule({
      imports: [CommunityDeckInspectorComponent],
      providers: [
        provideRouter([]),
        importProvidersFrom(LucideAngularModule.pick({ BarChart3, ChevronDown, History, Layers3, SearchX, ShieldCheck, Shuffle })),
        CommunityDeckViewerStore,
        { provide: DECK_VIEW_STORE, useExisting: CommunityDeckViewerStore },
        { provide: DECK_ANALYSIS_STORE, useExisting: CommunityDeckViewerStore },
      ],
    }).compileComponents();

    const deck = {
      ...buildDeckDetail(),
      cards: [
        deckCard('removal', 'main', { ...card('Removal', 'Instant', '{W}', ['W']), oracleText: 'Destroy target creature.' }),
        deckCard('ramp', 'main', { ...card('Ramp', 'Sorcery', '{G}', ['G']), oracleText: 'Add one mana of any color.' }, 2),
        deckCard('draw', 'main', { ...card('Draw', 'Creature', '{G}', ['G']), oracleText: 'Draw a card.' }, 3),
        deckCard('land', 'main', card('Forest', 'Basic Land — Forest', null, ['G']), 8),
      ],
    };
    TestBed.inject(CommunityDeckViewerStore).setDeck(deck);
    const fixture = TestBed.createComponent(CommunityDeckInspectorComponent);
    fixture.componentRef.setInput('deck', deck);
    fixture.detectChanges();

    const counts = (selector: string) => Array.from(
      (fixture.nativeElement as HTMLElement).querySelectorAll(selector),
      (element) => Number(element.textContent?.trim()),
    );
    expect(counts('.analysis-types .analysis-list-count')).toEqual([8, 3, 2, 1]);
    expect(counts('.analysis-utilities .analysis-list-count')).toEqual([3, 2, 1]);
  });

  it('counts each mana source card once even when it produces multiple colors', () => {
    TestBed.configureTestingModule({ providers: [CommunityDeckViewerStore] });
    const dualLand = {
      ...card('Dual Land', 'Land', null, ['W', 'U']),
      oracleText: '{T}: Add {W} or {U}.',
    };
    const store = TestBed.inject(CommunityDeckViewerStore);
    store.setDeck({ ...buildDeckDetail(), cards: [deckCard('dual-land', 'main', dualLand, 2)] });
    expect(store.manaSourceCardCount()).toBe(2);
    expect(store.manaSourceTotal()).toBe(4);
  });

  it('excludes colored sources and costs for a colorless commander', () => {
    TestBed.configureTestingModule({ providers: [CommunityDeckViewerStore] });
    const commander = card('Colorless Commander', 'Legendary Creature', null, []);
    const redLand = { ...card('Red Land', 'Land', null, ['R']), oracleText: '{T}: Add {R}.' };
    const redSpell = card('Red Spell', 'Instant', '{R}', ['R']);
    const store = TestBed.inject(CommunityDeckViewerStore);
    store.setDeck({
      ...buildDeckDetail(),
      commanders: [commander],
      cards: [
        deckCard('commander', 'commander', commander),
        deckCard('land', 'main', redLand),
        deckCard('spell', 'main', redSpell),
      ],
    });

    expect(store.manaSourceProfiles()).toEqual([]);
  });
});

function buildDeckDetail(): CommunityDeckDetail {
  const commander = card('Atraxa, Praetors\' Voice', 'Legendary Creature', '{1}{G}{W}{U}{B}', ['G', 'W', 'U', 'B']);
  const creature = card('Esper Sentinel', 'Artifact Creature', '{W}', ['W']);
  const instant = card('Swords to Plowshares', 'Instant', '{W}', ['W']);

  return {
    id: 'community-deck-1',
    publicSlug: 'community-deck-slug',
    name: 'Community Deck',
    format: 'commander',
    valid: true,
    cropImage: null,
    secondaryCropImage: null,
    commanderName: commander.name,
    colorIdentity: ['G', 'W', 'U', 'B'],
    updatedAt: '2026-06-26T12:00:00Z',
    likes: 0,
    copies: 0,
    creatorUserId: 'user-1',
    likedByViewer: false,
    visibility: 'public',
    folderId: null,
    commanders: [commander],
    cards: [
      deckCard('commander-card', 'commander', commander),
      deckCard('creature-card', 'main', creature),
      deckCard('instant-card', 'main', instant),
    ],
    sections: {
      commander: [deckCard('commander-card', 'commander', commander)],
      main: [deckCard('creature-card', 'main', creature), deckCard('instant-card', 'main', instant)],
      sideboard: [],
      maybeboard: [],
    },
    owner: {
      displayName: 'Tester',
    },
  };
}

function deckCard(id: string, section: DeckSection, card: Card, quantity = 1): DeckCard {
  return { id, section, card, quantity };
}

function card(
  name: string,
  typeLine: string,
  manaCost: string | null,
  colorIdentity: Array<'W' | 'U' | 'B' | 'R' | 'G'>,
): Card {
  return {
    id: `${name}-id`,
    scryfallId: `${name}-scryfall-id`,
    name,
    manaCost,
    typeLine,
    oracleText: null,
    colors: colorIdentity,
    colorIdentity,
    legalities: {},
    imageUris: {},
    layout: 'normal',
    commanderLegal: true,
    set: null,
    collectorNumber: null,
  };
}
