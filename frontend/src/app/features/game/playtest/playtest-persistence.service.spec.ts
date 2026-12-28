import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, Router } from '@angular/router';
import { vi } from 'vitest';
import { Deck } from '../../../core/models/deck.model';
import { User } from '../../../core/models/user.model';
import { basicPlaytestCard } from './playtest-deck';
import { PlaytestLaunchService } from './playtest-launch.service';
import { PlaytestPersistenceService } from './playtest-persistence.service';
import { PlaytestService } from './playtest.service';

const user: User = { id: 'player', email: 'player@example.com', displayName: 'Player', roles: [] };
const deck: Deck = {
  id: 'deck', name: 'Deck', format: 'commander', folderId: null,
  cards: [{ id: 'main', section: 'main', quantity: 12, card: basicPlaytestCard('Forest', 'forest') }],
};
let sessionId: string;

function configure(): void {
  TestBed.configureTestingModule({
    providers: [
      PlaytestService,
      { provide: ActivatedRoute, useValue: { snapshot: { data: { playtest: true }, paramMap: { get: () => sessionId } } } },
      { provide: Router, useValue: { url: '/decks/deck', navigate: () => Promise.resolve(true), navigateByUrl: () => Promise.resolve(true) } },
    ],
  });
}

describe('playtest persistence', () => {
  beforeEach(() => {
    sessionStorage.clear();
    localStorage.clear();
    sessionId = '';
    configure();
  });

  afterEach(() => { sessionStorage.clear(); localStorage.clear(); });

  it('restores the exact table and seed in a fresh service instance', () => {
    const launch = TestBed.inject(PlaytestLaunchService);
    launch.launch(deck);
    sessionId = launch.current()!.sessionId;
    const service = TestBed.inject(PlaytestService);
    const initial = service.start(user)!;
    const playing = service.mulligan(initial, 'keep');
    const changed = service.execute(playing, 'life.changed', { playerId: user.id, life: 32 });
    const manaPool = { W: 1, U: 0, B: 0, R: 2, G: 3, C: 0 };
    service.commit(changed, manaPool);

    TestBed.resetTestingModule();
    configure();
    const restoredService = TestBed.inject(PlaytestService);
    const restored = restoredService.start(user);
    expect(restored).toEqual(changed);
    expect(restoredService.restoredManaPool).toEqual(manaPool);
    expect(TestBed.inject(PlaytestLaunchService).current()?.deck.id).toBe(deck.id);
  });

  it('rejects another user and invalid stored data without deleting the owner session', () => {
    const launch = TestBed.inject(PlaytestLaunchService);
    launch.launch(deck);
    sessionId = launch.current()!.sessionId;
    TestBed.inject(PlaytestService).start(user);
    const persistence = TestBed.inject(PlaytestPersistenceService);
    expect(persistence.restore('missing-session-1234', user.id)).toBeNull();
    expect(persistence.restore(sessionId, user.id)).not.toBeNull();
    expect(persistence.restore(sessionId, 'another-user')).toBeNull();
    expect(persistence.restore(sessionId, user.id)).not.toBeNull();
    localStorage.setItem('commanderzone.playtest.session.player', '{broken');
    expect(persistence.restore(sessionId, user.id)).toBeNull();
  });

  it('starts fresh after restarting and removes the session on exit', () => {
    const launch = TestBed.inject(PlaytestLaunchService);
    launch.launch(deck);
    sessionId = launch.current()!.sessionId;
    const service = TestBed.inject(PlaytestService);
    const initial = service.start(user)!;
    service.commit(service.mulligan(initial, 'keep'));
    service.restart();
    expect(service.start(user)?.gamePhase).toBe('MULLIGAN');
    service.exit();
    expect(launch.current()).toBeNull();
    expect(TestBed.inject(PlaytestPersistenceService).restore(sessionId, user.id)).toBeNull();
  });

  it('prevents stale tabs and legacy storage from restoring a discarded game', () => {
    const launch = TestBed.inject(PlaytestLaunchService);
    launch.launch(deck);
    sessionId = launch.current()!.sessionId;
    const service = TestBed.inject(PlaytestService);
    const snapshot = service.start(user)!;
    const persistence = TestBed.inject(PlaytestPersistenceService);
    const saved = persistence.restore(sessionId, user.id)!;
    sessionStorage.setItem('commanderzone.playtest.session', JSON.stringify({ formatVersion: 1, ...saved }));

    service.dispose();
    persistence.save({ ...saved, snapshot });

    expect(persistence.restore(sessionId, user.id)).toBeNull();
    expect(sessionStorage.getItem('commanderzone.playtest.session')).toBeNull();
    expect(localStorage.getItem('commanderzone.playtest.session.player')).toBe('null');
    expect(launch.current()).toBeNull();
  });

  it('creates a new URL identity for each launch and replaces the previous session', () => {
    const launch = TestBed.inject(PlaytestLaunchService);
    const service = TestBed.inject(PlaytestService);
    launch.launch(deck);
    const firstId = launch.current()!.sessionId;
    sessionId = firstId;
    const first = service.start(user)!;
    launch.launch(deck);
    const secondId = launch.current()!.sessionId;
    expect(secondId).not.toBe(firstId);
    sessionId = secondId;
    service.start(user);
    expect(TestBed.inject(PlaytestPersistenceService).restore(firstId, user.id)).toBeNull();
    expect(TestBed.inject(PlaytestPersistenceService).restore(secondId, user.id)).not.toBeNull();
    const persistence = TestBed.inject(PlaytestPersistenceService);
    persistence.save({ sessionId: firstId, userId: user.id, deck, tokens: [], returnUrl: '/decks/deck', snapshot: first });
    persistence.clear(user.id, firstId);
    expect(persistence.restore(secondId, user.id)).not.toBeNull();
    expect(localStorage.length).toBe(1);
  });

  it('removes the previous save when a new game cannot be stored', () => {
    const launch = TestBed.inject(PlaytestLaunchService);
    const service = TestBed.inject(PlaytestService);
    launch.launch(deck);
    sessionId = launch.current()!.sessionId;
    service.start(user);
    const firstId = sessionId;
    launch.launch(deck);
    sessionId = launch.current()!.sessionId;
    const setItem = vi.spyOn(Storage.prototype, 'setItem').mockImplementationOnce(() => { throw new Error('Storage full'); });
    try {
      expect(service.start(user)).not.toBeNull();
      const persistence = TestBed.inject(PlaytestPersistenceService);
      expect(persistence.unavailable()).toBe(true);
      expect(persistence.restore(firstId, user.id)).toBeNull();
      expect(localStorage.length).toBe(0);
    } finally {
      setItem.mockRestore();
    }
  });
});
