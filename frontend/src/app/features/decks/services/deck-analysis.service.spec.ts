import { TestBed } from '@angular/core/testing';
import { Card } from '../../../core/models/card.model';
import { Deck } from '../../../core/models/deck.model';
import { DeckAnalysisService } from './deck-analysis.service';

describe('DeckAnalysisService', () => {
  let service: DeckAnalysisService;

  beforeEach(() => {
    TestBed.configureTestingModule({});
    service = TestBed.inject(DeckAnalysisService);
  });

  it('calculates curve, pips, lands and role heuristics', () => {
    const deck: Deck = {
      id: 'deck-1',
      name: 'Deck',
      format: 'commander',
      folderId: null,
      cards: [
        entry(1, 'commander', card('Commander', 'Legendary Creature', '{1}{G}', 'Draw a card.')),
        entry(10, 'main', card('Forest', 'Basic Land - Forest', null, null)),
        entry(1, 'main', card('Command Tower', 'Land', null, 'Add one mana of any color.')),
        entry(1, 'main', card('Cultivate', 'Sorcery', '{2}{G}', 'Search your library for a basic land card.')),
        entry(1, 'main', card('Swords to Plowshares', 'Instant', '{W}', 'Exile target creature.')),
        entry(1, 'main', card('Wrath of God', 'Sorcery', '{2}{W}{W}', 'Destroy all creatures.')),
        entry(1, 'main', card('Huge Spell', 'Sorcery', '{10}', 'Create a token.')),
      ],
    };

    const analysis = service.analyze(deck);

    expect(analysis.mainDeckCards).toBe(15);
    expect(analysis.landCount).toBe(11);
    expect(analysis.manaCurve).toHaveLength(10);
    expect(analysis.manaCurve.at(-1)?.manaValue).toBe(9);
    expect(analysis.manaCurve.find((bucket) => bucket.manaValue === 9)?.spells).toBe(1);
    expect(analysis.landTypes.find((land) => land.label === 'Forest')?.count).toBe(10);
    expect(analysis.colorPips['G']).toBe(1);
    expect(analysis.colorPips['W']).toBe(3);
    expect(analysis.manaCurve.find((bucket) => bucket.manaValue === 3)?.spells).toBe(1);
    expect(analysis.ramp.cards).toContain('Cultivate');
    expect(analysis.ramp.cards).not.toContain('Command Tower');
    expect(analysis.draw.cards).toHaveLength(0);
    expect(analysis.removal.cards).toContain('Swords to Plowshares');
    expect(analysis.wipes.cards).toContain('Wrath of God');
    expect(analysis.creatures.cards).toHaveLength(0);
    expect(analysis.instants.cards).toContain('Swords to Plowshares');
  });

  it('normalizes localized type lines before grouping lands and spell metrics', () => {
    const deck: Deck = {
      id: 'deck-2',
      name: 'Localized Deck',
      format: 'commander',
      folderId: null,
      cards: [
        entry(2, 'main', card('Bosque', 'Tierra basica - Bosque', null, null)),
        entry(1, 'main', card('Sello arcano', 'Artefacto', '{2}', '{T}: Agrega {C}.')),
        entry(1, 'main', card('Cultivar', 'Conjuro', '{2}{G}', 'Busca en tu biblioteca una carta de tierra basica.')),
      ],
    };

    const analysis = service.analyze(deck);

    expect(analysis.landCount).toBe(2);
    expect(analysis.landTypes.find((land) => land.label === 'Forest')?.count).toBe(2);
    expect(analysis.artifacts.cards).toContain('Sello arcano');
    expect(analysis.sorceries.cards).toContain('Cultivar');
  });

  it('counts tutors, recursion and protection independently in the main deck', () => {
    const deck: Deck = {
      id: 'support-deck',
      name: 'Support deck',
      format: 'commander',
      folderId: null,
      cards: [
        entry(2, 'main', card('Demonic Tutor', 'Sorcery', '{1}{B}', 'Search your library for a card, put that card into your hand, then shuffle.')),
        entry(1, 'main', card('Reanimate', 'Sorcery', '{B}', 'Put target creature card from a graveyard onto the battlefield under your control.')),
        entry(1, 'main', card('Heroic Intervention', 'Instant', '{1}{G}', 'Permanents you control gain hexproof and indestructible until end of turn.')),
        entry(1, 'main', card('Land search', 'Sorcery', '{2}{G}', 'Search your library for a basic land card, put it onto the battlefield, then shuffle.')),
        entry(1, 'main', card('Graveyard hate', 'Instant', '{W}', 'Exile target card from a graveyard.')),
        entry(1, 'commander', card('Commander', 'Creature', '{G}', 'You have hexproof.')),
      ],
    };

    const analysis = service.analyze(deck);
    expect(analysis.tutors.count).toBe(2);
    expect(analysis.tutors.cards).toEqual(['Demonic Tutor']);
    expect(analysis.recursion.cards).toEqual(['Reanimate']);
    expect(analysis.protection.cards).toEqual(['Heroic Intervention']);
  });

  it('does not classify graveyard hate or opposing searches as support', () => {
    const deck: Deck = {
      id: 'negative-deck',
      name: 'Negative cases',
      format: 'commander',
      folderId: null,
      cards: [
        entry(1, 'main', card('Hate', 'Instant', '{W}', 'Return target card from your graveyard to exile.')),
        entry(1, 'main', card('Opponent search', 'Sorcery', '{U}', "Target opponent searches their library for a card.")),
        entry(1, 'main', card('Remove protection', 'Instant', '{B}', 'Target creature loses hexproof and indestructible until end of turn.')),
      ],
    };
    const analysis = service.analyze(deck);
    expect([analysis.tutors.count, analysis.recursion.count, analysis.protection.count]).toEqual([0, 0, 0]);
  });
});

function entry(quantity: number, section: 'main' | 'commander', cardValue: Card) {
  return { id: `${cardValue.name}-${section}`, quantity, section, card: cardValue };
}

function card(name: string, typeLine: string, manaCost: string | null, oracleText: string | null): Card {
  return {
    id: name,
    scryfallId: name,
    name,
    manaCost,
    typeLine,
    oracleText,
    colors: [],
    colorIdentity: manaCost?.includes('G') ? ['G'] : manaCost?.includes('W') ? ['W'] : [],
    legalities: { commander: 'legal' },
    imageUris: {},
    layout: 'normal',
    commanderLegal: true,
    set: null,
    collectorNumber: null,
  };
}
