import { Injectable, inject } from '@angular/core';
import { Observable, of, shareReplay } from 'rxjs';
import { DeckVersionsApi } from '../../../core/api/deck-versions.api';
import { LanguagePreferencesService } from '../../../core/localization/language-preferences.service';
import { DeckVersionDetail, DeckVersionsResponse } from '../../../core/models/deck-version.model';
import { Deck } from '../../../core/models/deck.model';

@Injectable()
export class DeckVersionsCache {
  private readonly api = inject(DeckVersionsApi);
  private readonly language = inject(LanguagePreferencesService);
  private context: string | null = null;
  private listRequest: Observable<DeckVersionsResponse> | null = null;
  private readonly details = new Map<string, Observable<DeckVersionDetail>>();

  list(deck: Deck): Observable<DeckVersionsResponse> {
    this.useContext(deck);
    this.listRequest ??= this.api.list(deck.id).pipe(shareReplay({ bufferSize: 1, refCount: false }));
    return this.listRequest;
  }

  detail(deck: Deck, versionId: string): Observable<DeckVersionDetail> {
    this.useContext(deck);
    let request = this.details.get(versionId);
    if (!request) {
      request = this.api.detail(deck.id, versionId).pipe(shareReplay({ bufferSize: 1, refCount: false }));
      this.details.set(versionId, request);
    }
    return request;
  }

  replaceList(deck: Deck, response: DeckVersionsResponse): void {
    this.invalidate();
    this.useContext(deck);
    this.listRequest = of(response);
  }

  invalidate(): void {
    this.context = null;
    this.listRequest = null;
    this.details.clear();
  }

  private useContext(deck: Deck): void {
    const context = JSON.stringify([
      deck.id, deck.activeVersionId ?? null, deck.activeVersionRevision ?? null, this.language.cardLanguage(),
    ]);
    if (context !== this.context) {
      this.invalidate();
      this.context = context;
    }
  }
}
