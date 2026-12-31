import { importProvidersFrom } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, provideRouter, Router } from '@angular/router';
import { ChevronDown, ChevronLeft, ChevronRight, Copy, Globe, Heart, LucideAngularModule, Search } from 'lucide-angular';
import { of } from 'rxjs';
import { CommunityApi } from '../../../core/api/community.api';
import { DeckFormatsApi } from '../../../core/api/deck-formats.api';
import { LanguagePreferencesService } from '../../../core/localization/language-preferences.service';
import { CommunityCacheService } from '../data-access/community-cache.service';
import { CommunityDeckListPageComponent } from './community-deck-list-page.component';

describe('CommunityDeckListPageComponent', () => {
  it.each([false, true])('loads the right deck list with precons=%s', async (precons) => {
    const firstPage = {
        decks: [
          {
            id: 'deck-1',
            publicSlug: 'atraxa-grand-unifier-atraxa-tokens-d3ck0001',
            canonicalPath: '/community/decks/atraxa-grand-unifier-atraxa-tokens-d3ck0001/',
            name: 'Atraxa Tokens',
            format: 'commander',
            valid: true,
            cropImage: 'https://cards.test/atraxa.jpg',
            commanderName: 'Atraxa, Grand Unifier',
            colorIdentity: ['W', 'U', 'B', 'G'],
            updatedAt: '2026-06-26T00:00:00Z',
            likes: 0,
            copies: 0,
            creatorUserId: 'user-1',
          },
        ],
        page: 1,
        limit: 20,
        total: 21,
        totalPages: 2,
        hasMore: true,
      };
    const secondPage = {
      decks: [
        {
          id: 'deck-2',
          publicSlug: 'tymna-thrasios-partner-value-commander-d3ck0002',
          canonicalPath: '/community/decks/tymna-thrasios-partner-value-commander-d3ck0002/',
          name: 'Partner Value',
          format: 'commander',
          valid: true,
          cropImage: 'https://cards.test/tymna.jpg',
          commanderName: 'Tymna the Weaver / Thrasios, Triton Hero',
          colorIdentity: ['W', 'U', 'B', 'G'],
          updatedAt: '2026-06-27T00:00:00Z',
          likes: 0,
          copies: 0,
          creatorUserId: 'user-1',
        },
      ],
      page: 2,
      limit: 20,
      total: 21,
      totalPages: 2,
      hasMore: false,
    };
    const api = {
      decks: vi.fn((filters: { page?: number }) => of(filters.page === 2 ? secondPage : firstPage)),
    };
    const deckFormatsApi = {
      list: vi.fn().mockReturnValue(of({ data: [{ id: 'commander', name: 'Commander' }] })),
    };

    await TestBed.configureTestingModule({
      imports: [CommunityDeckListPageComponent],
      providers: [
        provideRouter([]),
        { provide: ActivatedRoute, useValue: { snapshot: { data: { precon: precons } } } },
        importProvidersFrom(LucideAngularModule.pick({ ChevronDown, ChevronLeft, ChevronRight, Copy, Globe, Heart, Search })),
        { provide: CommunityApi, useValue: api },
        { provide: DeckFormatsApi, useValue: deckFormatsApi },
        { provide: LanguagePreferencesService, useValue: { cardLanguage: () => 'es' } },
      ],
    }).compileComponents();

    const router = TestBed.inject(Router);
    const navigateSpy = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);
    const fixture = TestBed.createComponent(CommunityDeckListPageComponent);
    fixture.detectChanges();
    await vi.waitFor(() => expect(fixture.componentInstance.loading()).toBe(false));
    fixture.detectChanges();

    if (precons) {
      expect(api.decks).toHaveBeenCalledWith({ page: 1, precons: true, lang: 'es' });
      expect(deckFormatsApi.list).not.toHaveBeenCalled();
      expect(fixture.nativeElement.textContent).toContain('Preconstructed decks');
      expect(fixture.nativeElement.querySelector('app-format-select')).toBeNull();
      fixture.componentInstance.setSearchQuery('TST');
      await fixture.componentInstance.applyFilters();
      expect(api.decks).toHaveBeenLastCalledWith({ page: 1, q: 'TST', precons: true, lang: 'es' });
      expect(TestBed.inject(CommunityCacheService).deckListState().searchQuery).toBe('');
      return;
    }

    expect(api.decks).toHaveBeenCalledWith({ page: 1 });
    expect(deckFormatsApi.list).toHaveBeenCalledTimes(1);
    expect(fixture.nativeElement.textContent).toContain('Search decks');
    expect(fixture.nativeElement.textContent).toContain('Atraxa Tokens');
    expect(fixture.componentInstance.totalPages()).toBe(2);
    expect(fixture.componentInstance.hasMore()).toBe(true);

    fixture.componentInstance.setSelectedBracket('3');
    await fixture.componentInstance.applyFilters();
    expect(api.decks).toHaveBeenLastCalledWith({ bracket: '3', page: 1 });

    await fixture.componentInstance.nextPage();
    fixture.detectChanges();
    expect(api.decks).toHaveBeenCalledWith({ bracket: '3', page: 2 });
    expect(fixture.nativeElement.textContent).toContain('Partner Value');

    fixture.componentInstance.openDeck({
      id: 'deck-1',
      publicSlug: 'atraxa-grand-unifier-atraxa-tokens-d3ck0001',
      canonicalPath: '/community/decks/atraxa-grand-unifier-atraxa-tokens-d3ck0001/',
      name: 'Atraxa Tokens',
      format: 'commander',
      valid: true,
      cropImage: 'https://cards.test/atraxa.jpg',
      commanderName: 'Atraxa, Grand Unifier',
      colorIdentity: ['W', 'U', 'B', 'G'],
      updatedAt: '2026-06-26T00:00:00Z',
      likes: 0,
      copies: 0,
      creatorUserId: 'user-1',
    });
    expect(navigateSpy).toHaveBeenCalledWith('/community/decks/atraxa-grand-unifier-atraxa-tokens-d3ck0001');
  });
});
