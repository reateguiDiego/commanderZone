import { DestroyRef, inject, Injectable } from '@angular/core';
import { ActivatedRoute } from '@angular/router';
import { fromEvent, Subscription } from 'rxjs';
import { Card } from '../../../core/models/card.model';
import { ChatReactionType, GameCommandType, GameSnapshot } from '../../../core/models/game.model';
import { User } from '../../../core/models/user.model';
import { shuffleItems } from '../../../shared/utils/shuffle-items';
import { updateGameSnapshotPlayer } from '../game-table/state/core/game-snapshot-mutation';
import type { ManaPool } from '../game-table/state/mana/game-table-mana-pool.state';
import { calculateMulliganState } from '../game-table/utils/mulligan-rules';
import { applyPlaytestCardCommand } from './playtest-card-operations';
import { createPlaytestSnapshot, playtestTokens } from './playtest-deck';
import { PlaytestLaunchService } from './playtest-launch.service';
import { PlaytestPersistenceService } from './playtest-persistence.service';
import { DEFAULT_PLAYTEST_MULLIGAN } from './playtest-mulligan-config';
import { numberValue, stringValue, zoneValue } from './playtest-payload';
import { applyPlaytestRelationCommand } from './playtest-relations';
import { appendPlaytestLog, appendPlaytestMulliganLog } from './playtest-log';
import { applyPlaytestZoneCommand } from './playtest-zone-operations';
import { PlaytestSessionLock, type PlaytestLockResult } from './playtest-session-lock';

@Injectable()
export class PlaytestService {
  private readonly route = inject(ActivatedRoute);
  private readonly launch = inject(PlaytestLaunchService);
  private readonly persistence = inject(PlaytestPersistenceService);
  private readonly destroyRef = inject(DestroyRef);
  private readonly sessionLock = new PlaytestSessionLock();
  private leavingDocument = false;
  private activeSessionId: string | null = null;
  readonly active = this.route.snapshot.data?.['playtest'] === true;
  readonly persistenceUnavailable = this.persistence.unavailable.asReadonly();
  private get sessionId(): string {
    return this.route.snapshot.paramMap?.get('id') ?? '';
  }
  private tokens: Card[] = [];
  private userId: string | null = null;
  restoredManaPool: ManaPool | undefined;

  constructor() {
    if (typeof window === 'undefined') return;
    const onPageHide = (): void => {
      this.leavingDocument = true;
      this.persistence.flush();
    };
    const onPageShow = (): void => { this.leavingDocument = false; };
    window.addEventListener('pagehide', onPageHide);
    window.addEventListener('pageshow', onPageShow);
    this.destroyRef.onDestroy(() => {
      window.removeEventListener('pagehide', onPageHide);
      window.removeEventListener('pageshow', onPageShow);
    });
  }

  localTokens(): readonly Card[] {
    return this.tokens;
  }

  watchForDiscardedSession(onDiscard: () => void): Subscription {
    if (typeof window === 'undefined') return new Subscription();
    return fromEvent<StorageEvent>(window, 'storage').subscribe(event => {
      const userId = this.userId;
      if (!userId || !this.persistence.isSessionStorageChange(event.key, userId)) return;
      if (this.persistence.savedSessionId(userId) !== this.sessionId) onDiscard();
    });
  }

  exit(): void {
    this.clearLocalState();
    this.launch.exit();
  }

  dispose(): void {
    // A document reload must retain the saved game for the next document.
    if (this.leavingDocument) {
      this.persistence.flush();
      this.sessionLock.release();
      return;
    }
    this.sessionLock.release();
    if (!this.userId) return;
    const sessionId = this.activeSessionId;
    this.clearLocalState();
    if (sessionId) this.launch.forget(sessionId);
  }

  acquireSession(userId: string): Promise<PlaytestLockResult> {
    return this.sessionLock.acquire(userId, this.sessionId);
  }

  releaseSession(): void {
    this.sessionLock.release();
  }

  private clearLocalState(): void {
    if (this.userId && this.activeSessionId) this.persistence.clear(this.userId, this.activeSessionId);
    this.tokens = [];
    this.restoredManaPool = undefined;
    this.userId = null;
    this.activeSessionId = null;
    this.sessionLock.release();
  }

  start(user: User): GameSnapshot | null {
    const pending = this.launch.isPending(this.sessionId);
    const saved = pending ? null : this.persistence.restore(this.sessionId, user.id);
    if (!pending && !saved) return null;
    this.restoredManaPool = saved?.manaPool;
    if (saved) this.launch.restore(saved);
    const data = this.launch.current(this.sessionId);
    if (!data || !Array.isArray(data.deck.cards)) return null;
    this.userId = user.id;
    this.activeSessionId = this.sessionId;
    this.tokens = playtestTokens(data.deck, data.tokens, data.unresolvedTokens);
    const snapshot = saved?.snapshot ?? createPlaytestSnapshot(data.deck, user, data.mulligan ?? DEFAULT_PLAYTEST_MULLIGAN);
    if (pending) this.commit(snapshot, this.restoredManaPool, true);
    this.launch.markStarted();
    return snapshot;
  }

  commit(snapshot: GameSnapshot, manaPool?: ManaPool, replace = false): void {
    const data = this.launch.current(this.sessionId);
    if (data && this.userId) this.persistence.save({ ...data, userId: this.userId, snapshot, manaPool }, replace);
  }

  scheduleCommit(snapshot: GameSnapshot, manaPool?: ManaPool): void {
    const data = this.launch.current(this.sessionId);
    if (data && this.userId) this.persistence.schedule({ ...data, userId: this.userId, snapshot, manaPool });
  }

  restart(): void {
    this.persistence.clear(this.userId ?? '', this.sessionId);
    this.launch.prepareRestart(this.sessionId);
  }

  execute(snapshot: GameSnapshot, type: GameCommandType, payload: Record<string, unknown>): GameSnapshot {
    const result = applyPlaytestZoneCommand(snapshot, type, payload)
      ?? applyPlaytestCardCommand(snapshot, type, payload, this.tokens)
      ?? applyPlaytestRelationCommand(snapshot, type, payload, this.tokens)
      ?? this.applyTableCommand(snapshot, type, payload);
    const updated = { ...result, version: snapshot.version + 1, updatedAt: new Date().toISOString() };
    return appendPlaytestLog(snapshot, updated, type, payload);
  }

  mulligan(snapshot: GameSnapshot, action: 'take' | 'keep' | 'scry', selected: readonly string[] = [],
    destination: 'TOP' | 'BOTTOM' = 'TOP'): GameSnapshot {
    const updated = this.applyMulligan(snapshot, action, selected, destination);
    if (updated === snapshot) return snapshot;
    return appendPlaytestMulliganLog({ ...updated, version: snapshot.version + 1, updatedAt: new Date().toISOString() }, action, destination);
  }

  private applyMulligan(snapshot: GameSnapshot, action: 'take' | 'keep' | 'scry', selected: readonly string[],
    destination: 'TOP' | 'BOTTOM'): GameSnapshot {
    const playerId = Object.keys(snapshot.players)[0];
    const player = playerId ? snapshot.players[playerId] : null;
    if (!playerId || !player?.mulligan || snapshot.gamePhase !== 'MULLIGAN') return snapshot;
    const current = player.mulligan;
    const config = snapshot.mulligan ?? { rule: 'LONDON', firstMulliganFree: true };
    if (action === 'take' && current.canTakeAnotherMulligan !== false) {
      const next = calculateMulliganState({ ...config, mulligansTaken: current.mulligansTaken + 1 });
      const library = shuffleItems([...player.zones.library, ...player.zones.hand].map(card => ({ ...card, zone: 'library' as const })));
      const hand = library.splice(0, next.drawCount).map(card => ({ ...card, zone: 'hand' as const }));
      return updateGameSnapshotPlayer(snapshot, playerId, p => ({
        ...p, zones: { ...p.zones, library, hand }, zoneCounts: undefined, handCount: undefined,
        mulligan: { ...next, status: 'DECIDING', ready: false, handCount: hand.length },
      }));
    }
    if (action === 'keep' && current.status === 'DECIDING') {
      const count = current.bottomSelectionCount ?? 0;
      const ids = [...new Set(selected)];
      const bottom = ids.flatMap(id => player.zones.hand.filter(c => c.instanceId === id));
      if (bottom.length !== count) return snapshot;
      const hand = player.zones.hand.filter(c => !ids.includes(c.instanceId));
      const orderedBottom = current.bottomOrderMode === 'RANDOM_SERVER_SIDE' ? shuffleItems(bottom) : bottom;
      const library = [...player.zones.library, ...orderedBottom.map(card => ({ ...card, zone: 'library' as const }))];
      const scrying = current.needsScryAfterKeep && library.length > 0;
      const next = updateGameSnapshotPlayer(snapshot, playerId, p => ({
        ...p, zones: { ...p.zones, hand, library }, zoneCounts: undefined, handCount: undefined,
        mulligan: { ...current, handCount: hand.length, ready: !scrying, status: scrying ? 'SCRYING' : 'READY',
          ...(scrying ? { scryCard: library[0] } : {}) },
      }));
      return scrying ? next : { ...next, gamePhase: 'PLAYING' };
    }
    if (action === 'scry' && current.status === 'SCRYING') {
      const library = [...player.zones.library];
      const top = library.shift();
      if (top) destination === 'TOP' ? library.unshift(top) : library.push(top);
      const next = updateGameSnapshotPlayer(snapshot, playerId, p => ({
        ...p, zones: { ...p.zones, library }, mulligan: { ...current, status: 'READY', ready: true, scryCard: undefined },
      }));
      return { ...next, gamePhase: 'PLAYING' };
    }
    return snapshot;
  }

  private applyTableCommand(snapshot: GameSnapshot, type: GameCommandType, payload: Record<string, unknown>): GameSnapshot {
    const playerId = stringValue(payload['playerId']);
    switch (type) {
      case 'life.changed':
        return updateGameSnapshotPlayer(snapshot, playerId, p => ({
          ...p, life: numberValue(payload['life'], p.life + numberValue(payload['delta'])),
        }));
      case 'commander.damage.changed':
        return updateGameSnapshotPlayer(snapshot, stringValue(payload['targetPlayerId']), p => ({
          ...p, commanderDamage: { ...p.commanderDamage, [stringValue(payload['commanderInstanceId'])]: Math.max(0, numberValue(payload['damage'])) },
        }));
      case 'counter.changed': {
        const scope = stringValue(payload['scope']);
        const key = stringValue(payload['key']);
        const playerScope = scope.startsWith('player:') ? scope.slice(7) : '';
        const value = (previous: number): number => numberValue(payload['value'], previous + numberValue(payload['delta']));
        if (playerScope) return updateGameSnapshotPlayer(snapshot, playerScope, p => ({
          ...p, counters: { ...p.counters, [key]: value(p.counters[key] ?? 0) },
        }));
        const counters = snapshot.counters?.[scope] ?? {};
        return { ...snapshot, counters: { ...snapshot.counters, [scope]: { ...counters, [key]: value(counters[key] ?? 0) } } };
      }
      case 'turn.changed':
        return { ...snapshot, turn: {
          activePlayerId: stringValue(payload['activePlayerId']) || snapshot.turn.activePlayerId,
          phase: stringValue(payload['phase']) || snapshot.turn.phase,
          number: numberValue(payload['number'], snapshot.turn.number),
        } };
      case 'game.concede':
        return { ...updateGameSnapshotPlayer(snapshot, playerId, p => ({ ...p, status: 'conceded' })),
          gamePhase: 'FINISHED', status: 'finished', finishReason: 'concede' };
      case 'chat.message': {
        const user = snapshot.players[playerId]?.user ?? Object.values(snapshot.players)[0]?.user;
        const message = stringValue(payload['message']).trim();
        return user && message ? { ...snapshot, chat: [...snapshot.chat, {
          id: 'local-chat-' + snapshot.version, userId: user.id, displayName: user.displayName,
          message, createdAt: new Date().toISOString(),
        }] } : snapshot;
      }
      case 'library.view':
      case 'library.reveal':
      case 'dice.rolled':
        return snapshot;
      case 'zone.random_card.selected': {
        const zone = zoneValue(payload['zone']);
        const cards = zone ? snapshot.players[playerId]?.zones[zone] ?? [] : [];
        const card = cards[Math.floor(Math.random() * cards.length)];
        return card && zone ? { ...snapshot, eventLog: [...snapshot.eventLog, {
          id: 'local-random-' + snapshot.version, type, cardPlayerId: playerId, cardZone: zone,
          cardInstanceId: card.instanceId, createdAt: new Date().toISOString(),
          actorId: playerId, displayName: snapshot.players[playerId]?.user.displayName,
          i18nKey: 'gameLog.zone.randomSelected', subject: { kind: 'player', playerId },
          params: { actorPlayerId: playerId, fromZone: zone, cardName: card.name },
        }] } : snapshot;
      }
      case 'chat.reaction.toggled': {
        const reaction = (['like', 'dislike', 'love', 'laugh', 'angry', 'vomit', 'cry'] as const)
          .find(value => value === payload['reaction']);
        const user = Object.values(snapshot.players)[0]?.user;
        if (!reaction || !user) return snapshot;
        return { ...snapshot, chat: snapshot.chat.map(message => {
          if (message.id !== payload['messageId']) return message;
          const entries = message.reactions?.[reaction] ?? [];
          const next = entries.some(entry => entry.userId === user.id)
            ? entries.filter(entry => entry.userId !== user.id)
            : [...entries, { userId: user.id, displayName: user.displayName, createdAt: new Date().toISOString() }];
          const reactions: Partial<Record<ChatReactionType, typeof next>> = { ...message.reactions, [reaction]: next };
          return { ...message, reactions };
        }) };
      }
      case 'disconnect.vote':
        return snapshot;
      default:
        throw new Error('Unsupported playtest action: ' + type);
    }
  }
}
