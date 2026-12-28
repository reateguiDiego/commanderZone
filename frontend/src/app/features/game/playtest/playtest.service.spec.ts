import { TestBed } from '@angular/core/testing';
import { ActivatedRoute } from '@angular/router';
import { Deck } from '../../../core/models/deck.model';
import { User } from '../../../core/models/user.model';
import { applyPlaytestCardCommand } from './playtest-card-operations';
import { basicPlaytestCard, createPlaytestSnapshot, playtestTokens, withCachedPlaytestImages } from './playtest-deck';
import { PlaytestLaunchService } from './playtest-launch.service';
import { PlaytestService } from './playtest.service';

const user: User = { id: 'player', email: 'player@example.com', displayName: 'Player', roles: [] };
const card = basicPlaytestCard('Forest', 'forest');
const commander = basicPlaytestCard('Commander', 'commander');
const deck: Deck = {
  id: 'deck', name: 'Test deck', format: 'commander', folderId: null,
  backgroundName: 'forest', sleevesName: 'gold',
  cards: [
    { id: 'main', section: 'main', quantity: 12, card },
    { id: 'command', section: 'commander', quantity: 1, card: commander },
    { id: 'side', section: 'sideboard', quantity: 2, card },
  ],
};

describe('local playtest', () => {
  let service: PlaytestService;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        PlaytestService,
        { provide: ActivatedRoute, useValue: { snapshot: { data: { playtest: true }, paramMap: { get: () => 'test-session-123456' } } } },
        { provide: PlaytestLaunchService, useValue: {
          isPending: () => true, markStarted: () => undefined,
          current: () => ({ sessionId: 'test-session-123456', deck, tokens: [], returnUrl: '/decks/deck' }),
        } },
      ],
    });
    service = TestBed.inject(PlaytestService);
  });

  it('creates a shuffled local table with only playable cards and deck cosmetics', () => {
    const snapshot = createPlaytestSnapshot(deck, user);
    const player = snapshot.players[user.id]!;
    expect(player.zones.hand).toHaveLength(7);
    expect(player.zones.library).toHaveLength(5);
    expect(player.zones.command[0]?.isCommander).toBe(true);
    expect(player.life).toBe(40);
    expect(player.backgroundName).toBe('forest');
    expect(player.sleevesName).toBe('gold');
    expect(snapshot.gamePhase).toBe('MULLIGAN');
    expect(new Set(Object.values(player.zones).flat().map(c => c.instanceId)).size).toBe(13);
  });

  it('uses image URLs already resolved by the editor without modifying the original deck', () => {
    const cached = withCachedPlaytestImages(deck, { forest: 'https://images.example.test/forest.jpg' });
    expect(deck.cards?.[0]?.card.imageUris.normal).toBeUndefined();
    expect(createPlaytestSnapshot(cached, user).players[user.id]?.zones.hand[0]?.imageUris?.['normal'])
      .toBe('https://images.example.test/forest.jpg');
    expect(cached.cards?.[1]?.card).toBe(commander);
  });

  it('handles the free mulligan and London bottom selection locally', () => {
    const initial = service.start(user)!;
    const free = service.mulligan(initial, 'take');
    expect(free.players[user.id]?.mulligan?.bottomSelectionCount).toBe(0);
    expect(free.players[user.id]?.zones.hand.every(c => c.zone === 'hand')).toBe(true);
    const second = service.mulligan(free, 'take');
    const bottom = second.players[user.id]!.zones.hand[0]!.instanceId;
    expect(service.mulligan(second, 'keep').gamePhase).toBe('MULLIGAN');
    const kept = service.mulligan(second, 'keep', [bottom]);
    expect(kept.gamePhase).toBe('PLAYING');
    expect(kept.players[user.id]?.zones.hand).toHaveLength(6);
    expect(kept.players[user.id]?.zones.library.at(-1)?.instanceId).toBe(bottom);
    expect(kept.players[user.id]?.zones.library.at(-1)?.zone).toBe('library');
    expect(initial.players[user.id]?.zones.hand).toHaveLength(7);
  });

  it('uses the selected rule and free mulligan setting for each opening hand', () => {
    const paris = createPlaytestSnapshot(deck, user, { rule: 'PARIS', firstMulliganFree: false });
    const reduced = service.mulligan(paris, 'take');
    expect(reduced.players[user.id]?.zones.hand).toHaveLength(6);
    expect(reduced.players[user.id]?.zones.library.every(card => card.zone === 'library')).toBe(true);
    expect(service.mulligan(reduced, 'keep').gamePhase).toBe('PLAYING');

    const vancouver = createPlaytestSnapshot(deck, user, { rule: 'VANCOUVER', firstMulliganFree: false });
    const kept = service.mulligan(service.mulligan(vancouver, 'take'), 'keep');
    expect(kept.players[user.id]?.mulligan?.status).toBe('SCRYING');
    expect(service.mulligan(kept, 'scry', [], 'BOTTOM').gamePhase).toBe('PLAYING');

    const generous = createPlaytestSnapshot(deck, user, { rule: 'GENEROUS', firstMulliganFree: true });
    const player = generous.players[user.id]!;
    expect(player.zones.hand).toHaveLength(10);
    expect(player.mulligan?.bottomSelectionCount).toBe(3);
    const selected = player.zones.hand.slice(0, 3).map(card => card.instanceId);
    expect(service.mulligan(generous, 'keep', selected).players[user.id]?.zones.hand).toHaveLength(7);
    expect(service.mulligan(generous, 'take').players[user.id]?.zones.hand).toHaveLength(10);
  });

  it('moves cards, counts commander casts once and removes battlefield relations on departure', () => {
    const initial = service.start(user)!;
    const id = initial.players[user.id]!.zones.command[0]!.instanceId;
    const moved = service.execute(initial, 'card.moved', { playerId: user.id, fromZone: 'command', toZone: 'battlefield', instanceId: id });
    expect(moved.counters?.['commander:' + id]?.['casts']).toBe(1);
    const linked = service.execute(moved, 'arrow.created', { fromInstanceId: id, toInstanceId: id });
    const returned = service.execute(linked, 'card.moved', { playerId: user.id, fromZone: 'battlefield', toZone: 'command', instanceId: id });
    expect(returned.arrows).toHaveLength(0);
    expect(returned.players[user.id]?.zones.command[0]?.instanceId).toBe(id);
    expect(initial.players[user.id]?.zones.command).toHaveLength(1);
  });

  it('draws, updates counters and removes tokens when they leave the battlefield', () => {
    const initial = service.start(user)!;
    const drawn = service.execute(initial, 'library.draw_many', { playerId: user.id, count: 2 });
    expect(drawn.players[user.id]?.zones.hand).toHaveLength(9);
    const created = service.execute(drawn, 'card.token.created', { playerId: user.id, quantity: 2, name: 'Goblin' });
    const tokenId = created.players[user.id]!.zones.battlefield[0]!.instanceId;
    const counted = service.execute(created, 'card.counter.changed', { instanceId: tokenId, counter: '+1/+1', delta: 2 });
    expect(counted.players[user.id]?.zones.battlefield[0]?.counters?.['+1/+1']).toBe(2);
    const removed = service.execute(counted, 'card.moved', { playerId: user.id, fromZone: 'battlefield', toZone: 'graveyard', instanceId: tokenId });
    expect(removed.players[user.id]?.zones.battlefield).toHaveLength(1);
    expect(removed.players[user.id]?.zones.graveyard).toHaveLength(0);
  });

  it('preserves the drop position and clears card reveals', () => {
    const initial = service.start(user)!;
    const id = initial.players[user.id]!.zones.hand[0]!.instanceId;
    const placed = service.execute(initial, 'card.moved', {
      playerId: user.id, fromZone: 'hand', toZone: 'battlefield', instanceId: id,
      position: { x: 0.3, y: 0.4, unit: 'ratio' }, faceDown: true,
    });
    expect(placed.players[user.id]?.zones.battlefield[0]?.position).toEqual({ x: 0.3, y: 0.4, unit: 'ratio' });
    expect(placed.players[user.id]?.zones.battlefield[0]?.faceDown).toBe(true);
    const revealed = service.execute(placed, 'card.revealed', { instanceIds: [id], to: 'all' });
    const hidden = service.execute(revealed, 'card.revealed', { instanceIds: [id], revealed: false });
    expect(revealed.players[user.id]?.zones.battlefield[0]?.revealedTo).toEqual(['all']);
    expect(hidden.players[user.id]?.zones.battlefield[0]?.revealedTo).toEqual([]);
  });

  it('places cards dragged from the library at the requested battlefield position', () => {
    const initial = service.start(user)!;
    const top = initial.players[user.id]!.zones.library[0]!;
    const position = { x: 0.42, y: 0.31, unit: 'ratio' } as const;
    const placed = service.execute(initial, 'library.move_top', {
      playerId: user.id, targetPlayerId: user.id, toZone: 'battlefield', count: 1, position,
    });
    expect(placed.players[user.id]?.zones.battlefield[0]?.instanceId).toBe(top.instanceId);
    expect(placed.players[user.id]?.zones.battlefield[0]?.position).toEqual(position);
    expect(placed.players[user.id]?.zones.library).toHaveLength(4);
    expect(initial.players[user.id]?.zones.library[0]?.instanceId).toBe(top.instanceId);
  });

  it('supports life, turns, helpers and library reordering without a transport', () => {
    const initial = service.start(user)!;
    const life = service.execute(initial, 'life.changed', { playerId: user.id, life: 37 });
    const turn = service.execute(life, 'turn.changed', { phase: 'combat', number: 2 });
    const helper = service.execute(turn, 'helper.created', { template: 'day_night', state: { mode: 'night' } });
    expect(helper.players[user.id]?.life).toBe(37);
    expect(helper.turn).toEqual({ activePlayerId: user.id, phase: 'combat', number: 2 });
    expect(helper.specialEntities?.[0]?.state['mode']).toBe('night');
    const top = helper.players[user.id]!.zones.library.slice(0, 2).reverse().map(c => c.instanceId);
    const reordered = service.execute(helper, 'library.reorder_top', { playerId: user.id, instanceIds: top });
    expect(reordered.players[user.id]?.zones.library.slice(0, 2).map(c => c.instanceId)).toEqual(top);
  });

  it('deduplicates associated tokens and provides a basic card for unresolved references', () => {
    const source = { ...card, allParts: [{ component: 'token', id: 'goblin', name: 'Goblin' }] };
    const tokens = playtestTokens({ ...deck, cards: [
      { id: 'one', section: 'main', quantity: 1, card: source },
      { id: 'two', section: 'main', quantity: 1, card: source },
    ] }, []);
    expect(tokens.map(token => token.name)).toEqual(['Goblin']);
    expect(tokens[0]?.imageUris).toEqual({});
  });

  it('provides token images from deck references without a backend lookup', () => {
    const id = '12345678-1234-1234-1234-123456789abc';
    const source = { ...card, allParts: [{ component: 'token', id, name: 'Goblin' }] };
    const tokens = playtestTokens({ ...deck, cards: [{ id: 'one', section: 'main', quantity: 1, card: source }] }, []);
    expect(tokens[0]?.imageUris.normal).toBe(`https://cards.scryfall.io/normal/front/1/2/${id}.jpg`);
  });

  it('uses the editor’s unresolved token references and retains their image on the battlefield', () => {
    const id = '12345678-1234-1234-1234-123456789abc';
    const sourceCard = { scryfallId: 'forest', name: 'Forest', section: 'main' as const };
    const tokens = playtestTokens(deck, [], [{
      sourceCard, resolved: false, token: { scryfallId: id, name: 'Goblin', uri: null },
    }]);
    const snapshot = createPlaytestSnapshot(deck, user);
    const created = applyPlaytestCardCommand(snapshot, 'card.token.created', {
      playerId: user.id, card: tokens[0],
    }, tokens)!;
    expect(created.players[user.id]?.zones.battlefield[0]?.imageUris?.['normal'])
      .toBe(`https://cards.scryfall.io/normal/front/1/2/${id}.jpg`);
  });

  it('uses an available token image when the normal size is missing', () => {
    const sourceCard = { scryfallId: 'forest', name: 'Forest', section: 'main' as const };
    const token = { ...basicPlaytestCard('Goblin', 'goblin'), imageUris: { small: 'https://example.com/goblin.jpg' } };
    expect(playtestTokens(deck, [{ sourceCard, token, resolved: true }])[0]?.imageUris.normal)
      .toBe('https://example.com/goblin.jpg');
  });
});
