import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';
import { DeckVersionDetail, DeckVersionsResponse } from '../models/deck-version.model';
import { API_BASE_URL } from './api.config';

@Injectable({ providedIn: 'root' })
export class DeckVersionsApi {
  private readonly http = inject(HttpClient);

  list(deckId: string): Observable<DeckVersionsResponse> {
    return this.http.get<DeckVersionsResponse>(this.url(deckId));
  }

  detail(deckId: string, versionId: string): Observable<DeckVersionDetail> {
    return this.http.get<DeckVersionDetail>(this.url(deckId, versionId));
  }

  create(deckId: string, name: string, sourceVersionId: string, sourceRevision: number): Observable<DeckVersionsResponse> {
    return this.http.post<DeckVersionsResponse>(this.url(deckId), { name, sourceVersionId, sourceRevision });
  }

  rename(deckId: string, versionId: string, name: string): Observable<DeckVersionsResponse> {
    return this.http.patch<DeckVersionsResponse>(this.url(deckId, versionId), { name });
  }

  remove(deckId: string, versionId: string, revision: number): Observable<DeckVersionsResponse> {
    return this.http.delete<DeckVersionsResponse>(this.url(deckId, versionId), { params: { revision } });
  }

  activate(deckId: string, versionId: string, activeVersionId: string, revision: number): Observable<DeckVersionsResponse> {
    return this.http.post<DeckVersionsResponse>(`${this.url(deckId, versionId)}/activate`, { activeVersionId, revision });
  }

  restore(deckId: string, versionId: string, changeId: string, revision: number): Observable<DeckVersionsResponse> {
    return this.http.post<DeckVersionsResponse>(`${this.url(deckId, versionId)}/changes/${changeId}/restore`, { revision });
  }

  private url(deckId: string, versionId?: string): string {
    const base = `${API_BASE_URL}/decks/${encodeURIComponent(deckId)}/versions`;
    return versionId ? `${base}/${encodeURIComponent(versionId)}` : base;
  }
}
