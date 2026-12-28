import { Card } from '../../../core/models/card.model';
import { Deck, DeckToken, UnresolvedDeckToken } from '../../../core/models/deck.model';
import { GameCardInstance, GameMulliganConfig, GameSnapshot, GameZones } from '../../../core/models/game.model';
import { User } from '../../../core/models/user.model';
import { shuffleItems } from '../../../shared/utils/shuffle-items';
import { bestCardImage } from '../../../shared/utils/card-image';
import { calculateMulliganState } from '../game-table/utils/mulligan-rules';
import { DEFAULT_PLAYTEST_MULLIGAN } from './playtest-mulligan-config';

export function emptyPlaytestZones(): GameZones {
  return { library: [], hand: [], battlefield: [], graveyard: [], exile: [], command: [] };
}

export function withCachedPlaytestImages(deck: Deck, cached: Readonly<Record<string, string | null>>): Deck {
  if (!Object.keys(cached).length) return deck;
  const withImage = (card: Card): Card => withCachedPlaytestCardImage(card, cached);
  return {
    ...deck,
    ...(deck.cards ? { cards: deck.cards.map(entry => ({ ...entry, card: withImage(entry.card) })) } : {}),
    ...(deck.commanders ? { commanders: deck.commanders.map(withImage) } : {}),
  };
}

export function withCachedPlaytestCardImage(card: Card, cached: Readonly<Record<string, string | null>>): Card {
  const url = cached[card.scryfallId];
  if (!url || bestCardImage(card)) return card;
  return { ...card, imageUris: { ...card.imageUris, normal: url } };
}

export function localCardId(): string {
  return globalThis.crypto?.randomUUID?.() ?? 'local-' + Date.now() + '-' + Math.random().toString(36).slice(2);
}

export function playtestCard(card: Card, ownerId: string, commander = false): GameCardInstance {
  return {
    instanceId: localCardId(), ownerId, controllerId: ownerId,
    scryfallId: card.scryfallId, name: card.name, imageUris: { ...card.imageUris },
    cardFaces: card.cardFaces, hasRulings: card.hasRulings, typeLine: card.typeLine,
    faceRuntimeStats: card.cardFaces?.map(face => ({
      defaultPower: face.power, defaultToughness: face.toughness,
      defaultLoyalty: face.loyalty, defaultDefense: face.defense ?? null,
      power: face.power, toughness: face.toughness, loyalty: face.loyalty,
      defense: face.defense ?? null, saga: null,
    })),
    layout: card.layout, manaCost: card.manaCost, oracleText: card.oracleText,
    colorIdentity: card.colorIdentity, power: card.power ?? null, toughness: card.toughness ?? null,
    loyalty: card.loyalty ?? null, defense: card.defense ?? null,
    defaultPower: card.power ?? null, defaultToughness: card.toughness ?? null,
    defaultLoyalty: card.loyalty ?? null, defaultDefense: card.defense ?? null,
    tapped: false, isCommander: commander,
  };
}

export function createPlaytestSnapshot(deck: Deck, user: User, config: GameMulliganConfig = DEFAULT_PLAYTEST_MULLIGAN): GameSnapshot {
  const zones = emptyPlaytestZones();
  const entries = deck.cards ?? [];
  for (const entry of entries) {
    if (entry.section !== 'main' && entry.section !== 'commander') continue;
    for (let count = 0; count < entry.quantity; count++) {
      const zone = entry.section === 'commander' ? 'command' : 'library';
      zones[zone].push({ ...playtestCard(entry.card, user.id, entry.section === 'commander'), zone });
    }
  }
  if (!zones.command.length) {
    zones.command = (deck.commanders ?? []).map(card => ({ ...playtestCard(card, user.id, true), zone: 'command' }));
  }
  zones.library = shuffleItems(zones.library);
  const mulligan = calculateMulliganState({ ...config, mulligansTaken: 0 });
  zones.hand = zones.library.splice(0, mulligan.drawCount);
  zones.hand = zones.hand.map(card => ({ ...card, zone: 'hand' }));
  return {
    version: 1, gamePhase: 'MULLIGAN', status: 'active', ownerId: user.id,
    mulligan: { ...config },
    players: {
      [user.id]: {
        user, isOnline: true, status: 'active', deckName: deck.name,
        colorIdentity: [...new Set(zones.command.flatMap(card => card.colorIdentity ?? []))],
        backgroundName: deck.backgroundName, sleevesName: deck.sleevesName,
        life: 40, zones, commanderDamage: {}, counters: {},
        mulligan: { ...mulligan, status: 'DECIDING', ready: false, handCount: zones.hand.length },
      },
    },
    turn: { activePlayerId: user.id, phase: 'untap', number: 1 },
    stack: [], arrows: [], attachments: [], battlefieldStacks: [], specialEntities: [],
    chat: [], eventLog: [], createdAt: new Date().toISOString(),
  };
}

export function basicPlaytestCard(name: string, id = 'local-card'): Card {
  return {
    id, scryfallId: id, name, manaCost: null, typeLine: null, oracleText: null,
    colors: [], colorIdentity: [], legalities: {}, imageUris: {}, layout: 'token',
    commanderLegal: false, set: null, collectorNumber: null,
  };
}

export function playtestTokens(deck: Deck, resolved: readonly DeckToken[], unresolved: readonly UnresolvedDeckToken[] = []): Card[] {
  const cards = new Map<string, Card>();
  for (const entry of resolved) cards.set(entry.token.scryfallId, withTokenImage(entry.token));
  for (const entry of unresolved) {
    if (entry.sourceCard.section !== 'main' && entry.sourceCard.section !== 'commander') continue;
    const { name, scryfallId } = entry.token;
    if (!cards.has(scryfallId)) cards.set(scryfallId, playtestTokenReference(name, scryfallId));
  }
  for (const entry of deck.cards ?? []) {
    if (entry.section !== 'main' && entry.section !== 'commander') continue;
    for (const part of entry.card.allParts ?? []) {
      if (part['component'] !== 'token' || typeof part['id'] !== 'string' || typeof part['name'] !== 'string') continue;
      if (!cards.has(part['id'])) cards.set(part['id'], playtestTokenReference(part['name'], part['id']));
    }
  }
  return [...cards.values()];
}

function playtestTokenReference(name: string, id: string): Card {
  return withTokenImage({ ...basicPlaytestCard(name, id), typeLine: 'Token' });
}

function withTokenImage(card: Card): Card {
  const imageUris = card.imageUris ?? {};
  const faceImages = card.cardFaces?.[0]?.imageUris;
  const normal = imageUris.normal || imageUris.large || imageUris.png || imageUris.small
    || faceImages?.normal || faceImages?.large || faceImages?.png || faceImages?.small;
  if (normal) return { ...card, imageUris: { ...imageUris, normal } };
  const id = card.scryfallId;
  if (!/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(id)) return { ...card, imageUris };
  const normalized = id.toLowerCase();
  const image = `https://cards.scryfall.io/normal/front/${normalized[0]}/${normalized[1]}/${normalized}.jpg`;
  return { ...card, imageUris: { ...imageUris, normal: image } };
}
