import { inject, Injectable, signal } from '@angular/core';
import { Router } from '@angular/router';
import { Deck, DeckToken, UnresolvedDeckToken } from '../../../core/models/deck.model';
import { GameMulliganConfig } from '../../../core/models/game.model';
import { DEFAULT_PLAYTEST_MULLIGAN } from './playtest-mulligan-config';
import { PlaytestLoadingService } from './playtest-loading.service';
import { withCachedPlaytestCardImage, withCachedPlaytestImages } from './playtest-deck';

export interface PlaytestLaunch {
  readonly sessionId: string;
  readonly deck: Deck;
  readonly tokens: readonly DeckToken[];
  readonly unresolvedTokens?: readonly UnresolvedDeckToken[];
  readonly returnUrl: string;
  readonly mulligan?: GameMulliganConfig;
}

export interface PlaytestSetupRequest {
  readonly deck: Deck;
  readonly tokens: readonly DeckToken[];
  readonly unresolvedTokens: readonly UnresolvedDeckToken[];
}

@Injectable({ providedIn: 'root' })
export class PlaytestLaunchService {
  private readonly router = inject(Router);
  private readonly loading = inject(PlaytestLoadingService);
  private launchData: PlaytestLaunch | null = null;
  private pendingSessionId: string | null = null;
  readonly setupRequest = signal<PlaytestSetupRequest | null>(null);

  configure(deck: Deck, tokens: readonly DeckToken[] = [], unresolvedTokens: readonly UnresolvedDeckToken[] = [],
    cachedImages: Readonly<Record<string, string | null>> = {}): void {
    this.setupRequest.set({
      deck: withCachedPlaytestImages(deck, cachedImages),
      tokens: tokens.map(entry => ({ ...entry, token: withCachedPlaytestCardImage(entry.token, cachedImages) })),
      unresolvedTokens: [...unresolvedTokens],
    });
  }

  cancelConfiguration(): void {
    this.setupRequest.set(null);
  }

  resume(sessionId: string): void {
    this.cancelConfiguration();
    this.navigateToSession(sessionId);
  }

  confirmConfiguration(mulligan: GameMulliganConfig): void {
    const request = this.setupRequest();
    if (!request) return;
    this.setupRequest.set(null);
    this.launch(request.deck, request.tokens, mulligan, request.unresolvedTokens);
  }

  launch(deck: Deck, tokens: readonly DeckToken[] = [], mulligan: GameMulliganConfig = DEFAULT_PLAYTEST_MULLIGAN,
    unresolvedTokens: readonly UnresolvedDeckToken[] = []): void {
    const sessionId = globalThis.crypto?.randomUUID?.()
      ?? 'local-' + Date.now().toString(36) + '-' + Math.random().toString(36).slice(2);
    this.launchData = { sessionId, deck, tokens: [...tokens], unresolvedTokens: [...unresolvedTokens], returnUrl: this.router.url, mulligan };
    this.pendingSessionId = sessionId;
    this.navigateToSession(sessionId);
  }

  private navigateToSession(sessionId: string): void {
    const finish = this.loading.track();
    try {
      void this.router.navigate(['/playtest', sessionId]).then(finish, finish);
    } catch (error) {
      finish();
      throw error;
    }
  }

  current(sessionId?: string): PlaytestLaunch | null {
    return sessionId === undefined || this.launchData?.sessionId === sessionId ? this.launchData : null;
  }

  isPending(sessionId: string): boolean {
    return this.pendingSessionId === sessionId;
  }

  markStarted(): void {
    this.pendingSessionId = null;
  }

  prepareRestart(sessionId: string): void {
    if (this.current(sessionId)) this.pendingSessionId = sessionId;
  }

  restore(data: PlaytestLaunch): void {
    this.launchData = { sessionId: data.sessionId, deck: data.deck, tokens: data.tokens, unresolvedTokens: data.unresolvedTokens, returnUrl: data.returnUrl,
      mulligan: data.mulligan ?? DEFAULT_PLAYTEST_MULLIGAN };
    this.pendingSessionId = null;
  }

  exit(): void {
    const url = this.launchData?.returnUrl ?? '/decks';
    this.forget(this.launchData?.sessionId ?? '');
    void this.router.navigateByUrl(url);
  }

  forget(sessionId: string): void {
    if (this.launchData?.sessionId === sessionId) this.launchData = null;
    if (this.pendingSessionId === sessionId) this.pendingSessionId = null;
  }
}
