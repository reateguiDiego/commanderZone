import { HttpClient, HttpParams } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';
import { API_BASE_URL } from './api.config';
import { withGlobalLoading } from '../loading/loading-context';
import { LanguagePreferencesService } from '../localization/language-preferences.service';
import {
  CommunityDeckDetailResponse,
  CommunityDeckCopyResponse,
  CommunityDeckLikeResponse,
  CommunityDeckListResponse,
  CommunityDiscoveryDetailResponse,
  CommunityHomeResponse,
  CommunityIndexableResponse,
  CommunityPreviewCardsResponse,
  CommunityUserResponse,
} from '../models/api-responses.model';
import { AdvancedAnalysisResponse } from '../models/deck-advanced-analysis.model';
import { Deck } from '../models/deck.model';
import { DeckAnalysis, DeckBracketAnalysisResponse } from '../models/deck-analysis.model';

export interface CommunityDeckListFilters {
  precons?: boolean;
  q?: string;
  commander?: string;
  format?: string;
  bracket?: string;
  colors?: string;
  lang?: string;
  page?: number;
}

export interface CommunityPreviewFilters {
  type?: string;
  colors?: string;
  lang?: string;
}

@Injectable({ providedIn: 'root' })
export class CommunityApi {
  private readonly http = inject(HttpClient);
  private readonly languagePreferences = inject(LanguagePreferencesService);

  home(lang?: string): Observable<CommunityHomeResponse> {
    return this.http.get<CommunityHomeResponse>(`${API_BASE_URL}/community`, {
      params: this.langParams(lang),
    });
  }

  decks(filters: CommunityDeckListFilters = {}): Observable<CommunityDeckListResponse> {
    return this.http.get<CommunityDeckListResponse>(`${API_BASE_URL}/community/${filters.precons ? 'precons' : 'decks'}`, {
      params: this.deckListParams(filters),
    });
  }

  deck(id: string, lang?: string, precon = false): Observable<CommunityDeckDetailResponse> {
    return this.http.get<CommunityDeckDetailResponse>(`${API_BASE_URL}/community/${precon ? 'precons' : 'decks'}/${id}`, {
      context: withGlobalLoading(),
      params: this.langParams(lang),
    });
  }

  getCommunityDeckAdvancedAnalysis(slug: string): Observable<AdvancedAnalysisResponse> {
    return this.http.get<AdvancedAnalysisResponse>(`${API_BASE_URL}/community/decks/${slug}/analysis/advanced`, {
      context: withGlobalLoading(),
      params: this.langParams(this.languagePreferences.cardLanguage()),
    });
  }

  getCommunityDeckAnalysis(slug: string): Observable<DeckAnalysis> {
    return this.http.get<DeckAnalysis>(`${API_BASE_URL}/community/decks/${slug}/analysis`, {
      context: withGlobalLoading(),
      params: this.langParams(this.languagePreferences.cardLanguage()),
    });
  }

  getCommunityDeckBracketAnalysis(slug: string): Observable<DeckBracketAnalysisResponse> {
    let params = this.langParams(this.languagePreferences.cardLanguage()) ?? new HttpParams();
    params = params.set('view', 'bracket');

    return this.http.get<DeckBracketAnalysisResponse>(`${API_BASE_URL}/community/decks/${slug}/analysis`, {
      context: withGlobalLoading(),
      params,
    });
  }

  likeDeck(id: string): Observable<CommunityDeckLikeResponse> {
    return this.http.post<CommunityDeckLikeResponse>(`${API_BASE_URL}/community/decks/${id}/like`, {});
  }

  copyPrecon(id: string): Observable<{ deck: Deck; source?: never }> {
    return this.http.post<{ deck: Deck }>(
      `${API_BASE_URL}/community/precons/${id}/copy`, {}, {
        params: this.langParams(this.languagePreferences.cardLanguage()),
      },
    );
  }

  copyDeck(id: string, lang?: string): Observable<CommunityDeckCopyResponse> {
    return this.http.post<CommunityDeckCopyResponse>(`${API_BASE_URL}/community/decks/${id}/copy`, {}, {
      params: this.langParams(lang),
    });
  }

  indexable(): Observable<CommunityIndexableResponse> {
    return this.http.get<CommunityIndexableResponse>(`${API_BASE_URL}/community/indexable`);
  }

  user(username: string, filters: CommunityDeckListFilters = {}): Observable<CommunityUserResponse> {
    return this.http.get<CommunityUserResponse>(`${API_BASE_URL}/community/users/${encodeURIComponent(username)}`, {
      params: this.deckListParams(filters),
    });
  }

  commander(slug: string, lang?: string): Observable<CommunityDiscoveryDetailResponse> {
    return this.http.get<CommunityDiscoveryDetailResponse>(`${API_BASE_URL}/community/commanders/${slug}`, {
      params: this.langParams(lang),
    });
  }

  card(slug: string, lang?: string): Observable<CommunityDiscoveryDetailResponse> {
    return this.http.get<CommunityDiscoveryDetailResponse>(`${API_BASE_URL}/community/cards/${slug}`, {
      params: this.langParams(lang),
    });
  }

  topCommanders(filters: CommunityPreviewFilters = {}): Observable<CommunityPreviewCardsResponse> {
    return this.http.get<CommunityPreviewCardsResponse>(`${API_BASE_URL}/community/top-commanders`, {
      params: this.queryParams(filters),
    });
  }

  topCards(filters: CommunityPreviewFilters = {}): Observable<CommunityPreviewCardsResponse> {
    return this.http.get<CommunityPreviewCardsResponse>(`${API_BASE_URL}/community/top-cards`, {
      params: this.queryParams(filters),
    });
  }

  private langParams(lang?: string): HttpParams | undefined {
    return typeof lang === 'string' && lang.trim() !== ''
      ? new HttpParams().set('lang', lang)
      : undefined;
  }

  private deckListParams(filters: CommunityDeckListFilters): HttpParams | undefined {
    let params = new HttpParams();
    for (const [key, value] of Object.entries(filters)) {
      if (typeof value === 'string' && value.trim() !== '') {
        params = params.set(key, value);
      } else if (typeof value === 'number' && Number.isFinite(value) && value > 0) {
        params = params.set(key, String(Math.floor(value)));
      }
    }

    return params.keys().length > 0 ? params : undefined;
  }

  private queryParams<T extends object>(filters: T): HttpParams | undefined {
    let params = new HttpParams();

    for (const [key, value] of Object.entries(filters as Record<string, unknown>)) {
      if (typeof value === 'string' && value.trim() !== '') {
        params = params.set(key, value.trim());
      }
    }

    return params.keys().length > 0 ? params : undefined;
  }
}
