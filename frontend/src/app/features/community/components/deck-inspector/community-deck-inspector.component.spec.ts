import { Component, importProvidersFrom, inject } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { BarChart3, ChevronDown, History, Layers3, LucideAngularModule, SearchX, ShieldCheck, Shuffle, X } from 'lucide-angular';
import { Card } from '../../../../core/models/card.model';
import { CommunityDeckDetail } from '../../../../core/models/community.model';
import { DeckCard, DeckSection } from '../../../../core/models/deck.model';
import { DECK_ANALYSIS_STORE } from '../../../decks/deck-editor/deck-analysis-panel/deck-analysis-store.token';
import { DeckAnalysisPanelComponent } from '../../../decks/deck-editor/deck-analysis-panel/deck-analysis-panel.component';
import { DeckAnalysisTooltipComponent } from '../../../decks/deck-editor/deck-analysis-panel/deck-analysis-tooltip/deck-analysis-tooltip.component';
import { DECK_VIEW_STORE } from '../../../decks/deck-editor/deck-view-store.token';
import { CommunityDeckInspectorComponent } from './community-deck-inspector.component';
import { CommunityDeckViewerStore } from '../deck-viewer/community-deck-viewer.store';

@Component({
  imports: [DeckAnalysisPanelComponent, DeckAnalysisTooltipComponent],
  template: `
    <app-deck-analysis-panel />
    @if (store.hoverList(); as hover) {
      <app-deck-analysis-tooltip [hover]="hover" (dismissed)="store.hideHoverList()" />
    }
  `,
})
class AnalysisTestHost {
  readonly store = inject(CommunityDeckViewerStore);
}

describe('CommunityDeckInspectorComponent', () => {
  it('shows analysis navigation and starts sideboard and considering collapsed in the viewer', async () => {
    await TestBed.configureTestingModule({
      imports: [CommunityDeckInspectorComponent],
      providers: [
        provideRouter([]),
        importProvidersFrom(LucideAngularModule.pick({ BarChart3, ChevronDown, History, Layers3, SearchX, ShieldCheck, Shuffle, X })),
        CommunityDeckViewerStore,
        { provide: DECK_VIEW_STORE, useExisting: CommunityDeckViewerStore },
        { provide: DECK_ANALYSIS_STORE, useExisting: CommunityDeckViewerStore },
      ],
    }).compileComponents();

    const base = buildDeckDetail();
    const sideboard = deckCard('side', 'sideboard', card('Side Creature', 'Creature', '{G}', ['G']));
    const considering = deckCard('maybe', 'maybeboard', card('Maybe Instant', 'Instant', '{U}', ['U']));
    const deck = {
      ...base,
      cards: [...base.cards, sideboard, considering],
      sections: { ...base.sections, sideboard: [sideboard], maybeboard: [considering] },
    };
    const store = TestBed.inject(CommunityDeckViewerStore);
    store.setDeck(deck);
    const fixture = TestBed.createComponent(CommunityDeckInspectorComponent);
    fixture.componentRef.setInput('deck', deck);
    fixture.detectChanges();

    expect(store.cardGroups().find((group) => group.id === 'sideboard')?.cards).toEqual([sideboard]);
    expect(store.cardGroups().find((group) => group.id === 'considering')?.cards).toEqual([considering]);
    expect(store.cardGroups().flatMap((group) => group.cards).filter((entry) => entry.id === 'maybe')).toHaveLength(1);
    expect(store.isGroupCollapsed('sideboard')).toBe(true);
    expect(store.isGroupCollapsed('considering')).toBe(true);
    expect(store.isGroupCollapsed('tokens')).toBe(true);
    store.toggleGroup('considering');
    store.setDeck({ ...deck });
    expect(store.isGroupCollapsed('considering')).toBe(false);
    expect(fixture.componentInstance.tabItems.map((item) => item.id)).toEqual(['analysis']);
    expect(fixture.nativeElement.querySelector('app-deck-analysis-panel')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('a.analysis-advanced-button')?.getAttribute('href'))
      .toBe('/community/decks/community-deck-slug/analysis');
  });

  it('shows hover card lists for analysis metrics', async () => {
    await TestBed.configureTestingModule({
      imports: [AnalysisTestHost],
      providers: [
        provideRouter([]),
        importProvidersFrom(LucideAngularModule.pick({ BarChart3, ChevronDown, History, Layers3, SearchX, ShieldCheck, Shuffle, X })),
        CommunityDeckViewerStore,
        { provide: DECK_VIEW_STORE, useExisting: CommunityDeckViewerStore },
        { provide: DECK_ANALYSIS_STORE, useExisting: CommunityDeckViewerStore },
      ],
    }).compileComponents();

    TestBed.inject(CommunityDeckViewerStore).setDeck(buildDeckDetail());
    const fixture = TestBed.createComponent(AnalysisTestHost);
    fixture.detectChanges();

    const hoverRow = fixture.nativeElement.querySelector('.hoverable-analysis-row') as HTMLElement | null;

    expect(hoverRow).not.toBeNull();

    hoverRow?.dispatchEvent(pointerEvent('pointerenter', 'mouse'));
    fixture.detectChanges();

    const hoverList = fixture.nativeElement.querySelector('.analysis-hover-list') as HTMLElement | null;
    expect(hoverList).not.toBeNull();
    expect(hoverList?.textContent).toContain('Esper Sentinel');

    hoverRow?.dispatchEvent(pointerEvent('pointerenter', 'touch'));
    hoverRow?.click();
    hoverRow?.dispatchEvent(pointerEvent('pointerleave', 'touch'));
    fixture.detectChanges();
    expect(TestBed.inject(CommunityDeckViewerStore).hoverList()?.pinnedBy).toBeDefined();

    hoverList?.dispatchEvent(new Event('scroll'));
    expect(TestBed.inject(CommunityDeckViewerStore).hoverList()?.pinnedBy).toBeDefined();
    document.body.dispatchEvent(new Event('scroll'));
    expect(TestBed.inject(CommunityDeckViewerStore).hoverList()).toBeNull();

    hoverRow?.click();
    document.body.dispatchEvent(pointerEvent('pointerdown', 'touch'));
    fixture.detectChanges();
    expect(TestBed.inject(CommunityDeckViewerStore).hoverList()).toBeNull();

    expect(hoverList?.classList.contains('app-pretty-scroll')).toBe(true);
  });

  it('orders type and utility counts from highest to lowest', async () => {
    await TestBed.configureTestingModule({
      imports: [DeckAnalysisPanelComponent],
      providers: [
        provideRouter([]),
        importProvidersFrom(LucideAngularModule.pick({ BarChart3, ChevronDown, History, Layers3, SearchX, ShieldCheck, Shuffle, X })),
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
    const fixture = TestBed.createComponent(DeckAnalysisPanelComponent);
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

function pointerEvent(type: string, pointerType: 'mouse' | 'touch'): MouseEvent {
  const event = new MouseEvent(type, { bubbles: true, clientX: 80, clientY: 120 });
  Object.defineProperty(event, 'pointerType', { value: pointerType });
  return event;
}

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
