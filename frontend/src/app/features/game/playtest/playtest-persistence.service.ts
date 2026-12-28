import { inject, Injectable, OnDestroy, signal } from '@angular/core';
import { Deck, DeckToken, UnresolvedDeckToken } from '../../../core/models/deck.model';
import { GameMulliganConfig, GameSnapshot } from '../../../core/models/game.model';
import type { ManaPool } from '../game-table/state/mana/game-table-mana-pool.state';
import { record } from './playtest-payload';
import { DEFAULT_PLAYTEST_MULLIGAN, playtestMulliganConfig } from './playtest-mulligan-config';
import { compressPlaytestJson, decompressPlaytestJson } from './playtest-storage-codec';
import { summarizePlaytest, type PlaytestSummary } from './playtest-summary';
import { PlaytestLoadingService } from './playtest-loading.service';

const STORAGE_KEY = 'commanderzone.playtest.session';
const FORMAT_VERSION = 1;
const COMPRESSED_FORMAT_VERSION = 2;
const ZONES = ['library', 'hand', 'battlefield', 'graveyard', 'exile', 'command'] as const;

export interface PlaytestSession {
  readonly sessionId: string;
  readonly deck: Deck;
  readonly tokens: readonly DeckToken[];
  readonly unresolvedTokens?: readonly UnresolvedDeckToken[];
  readonly returnUrl: string;
  readonly userId: string;
  readonly snapshot: GameSnapshot;
  readonly mulligan?: GameMulliganConfig;
  readonly manaPool?: ManaPool;
}

interface CompressedPlaytest {
  readonly formatVersion: 2;
  readonly sessionId: string;
  readonly userId: string;
  readonly summary: PlaytestSummary | null;
  readonly gzip: string;
}

@Injectable({ providedIn: 'root' })
export class PlaytestPersistenceService implements OnDestroy {
  private readonly loading = inject(PlaytestLoadingService);
  readonly unavailable = signal(false);
  private pending: PlaytestSession | null = null;
  private timer: ReturnType<typeof setTimeout> | null = null;
  private revision = 0;
  private pendingCreate = false;
  private restored: { raw: string; session: PlaytestSession } | null = null;
  private readonly onPageHide = (): void => this.flush();

  constructor() {
    if (typeof window !== 'undefined') window.addEventListener('pagehide', this.onPageHide);
  }

  ngOnDestroy(): void {
    if (typeof window !== 'undefined') window.removeEventListener('pagehide', this.onPageHide);
    this.revision++;
    if (this.timer !== null) clearTimeout(this.timer);
    this.pending = null;
  }

  schedule(session: PlaytestSession, create = false): void {
    this.pendingCreate = create || (this.pending?.sessionId === session.sessionId && this.pendingCreate);
    this.pending = session;
    this.revision++;
    if (this.timer !== null) clearTimeout(this.timer);
    this.timer = setTimeout(() => {
      this.timer = null;
      void this.saveCompressed();
    }, 250);
  }

  flush(): void {
    if (this.timer !== null) clearTimeout(this.timer);
    this.timer = null;
    const session = this.pending;
    const create = this.pendingCreate;
    this.pending = null;
    this.pendingCreate = false;
    this.revision++;
    if (session) {
      try {
        const missing = globalThis.localStorage.getItem(this.userKey(session.userId)) === null;
        this.save(session, create && missing);
      } catch {
        this.unavailable.set(true);
      }
    }
  }

  private async saveCompressed(foreground = false): Promise<void> {
    const session = this.pending;
    const revision = this.revision;
    if (!session) return;
    const finish = foreground || this.pendingCreate ? this.loading.track() : () => undefined;
    try {
      const json = JSON.stringify({ formatVersion: FORMAT_VERSION, ...session });
      const gzip = await compressPlaytestJson(json);
      if (revision !== this.revision || this.pending !== session) return;
      if (!gzip) { this.useUncompressed(session); return; }
      const envelope: CompressedPlaytest = {
        formatVersion: COMPRESSED_FORMAT_VERSION, sessionId: session.sessionId, userId: session.userId,
        summary: summarizePlaytest(session), gzip,
      };
      const compressed = JSON.stringify(envelope);
      if (compressed.length >= json.length) { this.useUncompressed(session); return; }
      const key = this.userKey(session.userId);
      const current = globalThis.localStorage.getItem(key);
      if ((!current && !this.pendingCreate)
        || (current && record(JSON.parse(current))?.['sessionId'] !== session.sessionId)) {
        this.cancelPending(session.userId, session.sessionId);
        this.unavailable.set(true);
        return;
      }
      globalThis.localStorage.setItem(key, compressed);
      this.restored = { raw: compressed, session };
      this.cancelPending(session.userId, session.sessionId);
      this.unavailable.set(false);
    } catch {
      if (revision === this.revision && this.pending === session) this.useUncompressed(session);
    } finally {
      finish();
    }
  }

  private useUncompressed(session: PlaytestSession): void {
    if (this.pendingCreate) {
      this.cancelPending(session.userId, session.sessionId);
      this.unavailable.set(true);
      return;
    }
    this.save(session);
  }

  private compressInitial(session: PlaytestSession, create = false): void {
    this.schedule(session, create);
    if (this.timer !== null) clearTimeout(this.timer);
    this.timer = null;
    void this.saveCompressed(true);
  }

  private cancelPending(userId: string, sessionId?: string): void {
    if (!this.pending || this.pending.userId !== userId || (sessionId && this.pending.sessionId !== sessionId)) return;
    if (this.timer !== null) clearTimeout(this.timer);
    this.timer = null;
    this.pending = null;
    this.pendingCreate = false;
    this.revision++;
  }

  save(session: PlaytestSession, replace = false): void {
    this.cancelPending(session.userId, replace ? undefined : session.sessionId);
    try {
      const key = this.userKey(session.userId);
      const current = globalThis.localStorage.getItem(key);
      if (!replace && (!current || record(JSON.parse(current))?.['sessionId'] !== session.sessionId)) {
        this.unavailable.set(true);
        return;
      }
      if (replace) {
        globalThis.localStorage.removeItem(key);
        this.clearLegacyForUser(session.userId);
      }
      globalThis.localStorage.setItem(key, JSON.stringify({ formatVersion: FORMAT_VERSION, ...session }));
      this.restored = null;
      this.clearLegacyForUser(session.userId);
      this.unavailable.set(false);
      if (replace) this.compressInitial(session);
    } catch {
      this.unavailable.set(true);
      // A new uncompressed save can exceed quota while its gzip version fits.
      if (replace) this.compressInitial(session, true);
    }
  }

  restore(sessionId: string, userId: string): PlaytestSession | null {
    if (!isPlaytestSessionId(sessionId)) return null;
    try {
      const raw = globalThis.localStorage.getItem(this.userKey(userId));
      if (raw && this.restored?.raw === raw && this.restored.session.userId === userId
        && this.restored.session.sessionId === sessionId) return this.restored.session;
      const legacy = raw ? null : globalThis.sessionStorage.getItem(STORAGE_KEY);
      if (!raw && !legacy) return null;
      const value: unknown = JSON.parse(raw ?? legacy!);
      if (record(value)?.['sessionId'] !== sessionId) return null;
      const session = this.validate(value, userId);
      if (!session) return null;
      if (!raw) this.save(session, true);
      return session;
    } catch {
      return null;
    }
  }

  /** Hydrates a compressed save before the route activates. Legacy saves remain readable. */
  async restoreAsync(sessionId: string, userId: string): Promise<PlaytestSession | null> {
    const existing = this.restore(sessionId, userId);
    if (existing || !isPlaytestSessionId(sessionId)) return existing;
    try {
      const key = this.userKey(userId);
      const raw = globalThis.localStorage.getItem(key);
      const data = raw ? record(JSON.parse(raw)) : null;
      if (!raw || data?.['formatVersion'] !== COMPRESSED_FORMAT_VERSION || data['userId'] !== userId
        || data['sessionId'] !== sessionId || typeof data['gzip'] !== 'string') return null;
      const json = await decompressPlaytestJson(data['gzip']);
      if (!json || globalThis.localStorage.getItem(key) !== raw) return null;
      const session = this.validate(JSON.parse(json), userId);
      if (!session || session.sessionId !== sessionId) return null;
      this.restored = { raw, session };
      return session;
    } catch {
      return null;
    }
  }

  savedSessionId(userId: string): string | null {
    const data = this.readStoredHeader(userId);
    return typeof data?.['sessionId'] === 'string' && isPlaytestSessionId(data['sessionId']) ? data['sessionId'] : null;
  }

  savedSummary(userId: string): PlaytestSummary | null {
    const data = this.readStoredHeader(userId);
    if (!data) return null;
    if (data['formatVersion'] !== COMPRESSED_FORMAT_VERSION) return summarizePlaytest(this.savedSession(userId));
    const summary = record(data['summary']);
    if (!summary || summary['userId'] !== userId || summary['sessionId'] !== data['sessionId']
      || typeof summary['sessionId'] !== 'string' || !isPlaytestSessionId(summary['sessionId'])
      || typeof summary['deckName'] !== 'string' || typeof summary['commanderNames'] !== 'string'
      || !Array.isArray(summary['colors']) || !summary['colors'].every(color => typeof color === 'string')
      || (summary['artwork'] !== null && typeof summary['artwork'] !== 'string')) return null;
    return summary as unknown as PlaytestSummary;
  }

  private readStoredHeader(userId: string): Record<string, unknown> | null {
    if (!userId) return null;
    try {
      const raw = globalThis.localStorage.getItem(this.userKey(userId))
        ?? globalThis.sessionStorage.getItem(STORAGE_KEY);
      const data = raw ? record(JSON.parse(raw)) : null;
      return data?.['userId'] === userId ? data : null;
    } catch {
      return null;
    }
  }

  savedSession(userId: string): PlaytestSession | null {
    if (!userId) return null;
    try {
      const raw = globalThis.localStorage.getItem(this.userKey(userId))
        ?? globalThis.sessionStorage.getItem(STORAGE_KEY);
      if (!raw) return null;
      if (this.restored?.raw === raw && this.restored.session.userId === userId) return this.restored.session;
      const value: unknown = JSON.parse(raw);
      const sessionId = record(value)?.['sessionId'];
      return typeof sessionId === 'string' && isPlaytestSessionId(sessionId)
        ? this.validate(value, userId) : null;
    } catch {
      return null;
    }
  }

  isSessionStorageChange(key: string | null, userId: string): boolean {
    return key === null || key === this.userKey(userId) || key === STORAGE_KEY;
  }

  clear(userId: string, sessionId?: string): void {
    if (!userId) return;
    this.cancelPending(userId, sessionId);
    if (this.restored?.session.userId === userId && (!sessionId || this.restored.session.sessionId === sessionId)) {
      this.restored = null;
    }
    try {
      const key = this.userKey(userId);
      const current = globalThis.localStorage.getItem(key);
      if (sessionId && current && record(JSON.parse(current))?.['sessionId'] !== sessionId) return;
      // Keep only a deletion marker so older tabs and legacy sessionStorage cannot restore the game.
      try {
        globalThis.localStorage.setItem(key, 'null');
      } catch {
        globalThis.localStorage.removeItem(key);
      }
      this.clearLegacyForUser(userId);
    } catch {
      // Storage may be disabled by the browser.
    }
    this.unavailable.set(false);
  }

  private userKey(userId: string): string {
    return `${STORAGE_KEY}.${encodeURIComponent(userId)}`;
  }

  private clearLegacyForUser(userId: string): void {
    try {
      const raw = globalThis.sessionStorage.getItem(STORAGE_KEY);
      if (!raw) return;
      if (record(JSON.parse(raw))?.['userId'] === userId) globalThis.sessionStorage.removeItem(STORAGE_KEY);
    } catch {
      // Session storage may be disabled.
    }
  }

  private validate(value: unknown, userId: string): PlaytestSession | null {
    const data = record(value);
    const deck = record(data?.['deck']);
    const snapshot = record(data?.['snapshot']);
    const player = record(record(snapshot?.['players'])?.[userId]);
    const zones = record(player?.['zones']);
    const turn = record(snapshot?.['turn']);
    const returnUrl = data?.['returnUrl'];
    if (data?.['formatVersion'] !== FORMAT_VERSION || data['userId'] !== userId
      || typeof deck?.['id'] !== 'string' || !Array.isArray(deck['cards'])
      || !(deck['cards'] as unknown[]).every(entry => {
        const card = record(record(entry)?.['card']);
        return typeof card?.['scryfallId'] === 'string' && typeof card['name'] === 'string';
      })
      || !Array.isArray(data['tokens']) || typeof returnUrl !== 'string'
      || !returnUrl.startsWith('/') || returnUrl.startsWith('//') || returnUrl.includes('\\')
      || !snapshot || !player || record(player['user'])?.['id'] !== userId || !zones
      || !ZONES.every(zone => Array.isArray(zones[zone])
        && (zones[zone] as unknown[]).every(card => typeof record(card)?.['instanceId'] === 'string'))
      || !turn || typeof turn['phase'] !== 'string' || typeof turn['number'] !== 'number'
      || (data['manaPool'] !== undefined && !['W', 'U', 'B', 'R', 'G', 'C'].every(color => {
        const amount = record(data['manaPool'])?.[color];
        return typeof amount === 'number' && Number.isInteger(amount) && amount >= 0 && amount <= 99;
      }))
      || typeof snapshot['version'] !== 'number'
      || !['stack', 'arrows', 'chat', 'eventLog'].every(key => Array.isArray(snapshot[key]))
      || !['MULLIGAN', 'PLAYING', 'FINISHED'].includes(String(snapshot['gamePhase']))) return null;
    const mulligan = playtestMulliganConfig(data['mulligan'])
      ?? playtestMulliganConfig(snapshot['mulligan']) ?? DEFAULT_PLAYTEST_MULLIGAN;
    return { ...data, mulligan } as unknown as PlaytestSession;
  }
}

export function isPlaytestSessionId(value: string): boolean {
  return /^[a-z0-9-]{16,80}$/.test(value);
}
