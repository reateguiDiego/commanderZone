import { importProvidersFrom, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { ChevronRight, Copy, Globe, Heart, Layers3, LucideAngularModule, Search, Sparkles, Trophy } from 'lucide-angular';
import { of } from 'rxjs';
import { CommunityApi } from '../../../core/api/community.api';
import { DeckFormatsApi } from '../../../core/api/deck-formats.api';
import { FriendsApi } from '../../../core/api/friends.api';
import { AuthStore } from '../../../core/auth/auth.store';
import { LanguagePreferencesService } from '../../../core/localization/language-preferences.service';
import { DeviceProfileService } from '../../../shared/services/device-profile.service';
import { CommunityPageComponent } from './community-page.component';

const formatTimesPlayed = (value: number): string => new Intl.NumberFormat().format(Math.trunc(value));

describe('CommunityPageComponent', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [CommunityPageComponent],
      providers: [
        provideRouter([]),
        importProvidersFrom(LucideAngularModule.pick({ ChevronRight, Copy, Globe, Heart, Layers3, Search, Sparkles, Trophy })),
        {
          provide: CommunityApi,
          useValue: {
            home: vi.fn().mockReturnValue(of({
              commanders: [
                { id: 'commander-1', scryfallId: 'commander-scryfall-1', name: 'Atraxa, Grand Unifier', cropImage: 'https://cards.test/atraxa.jpg', colors: ['W', 'U', 'B', 'G'], cardType: 'Legendary Creature - Phyrexian Angel', cardTypeIcon: 'creature', timesPlayed: 1800 },
                { id: 'commander-2', scryfallId: 'commander-scryfall-2', name: 'The Ur-Dragon', cropImage: 'https://cards.test/ur-dragon.jpg', colors: ['W', 'U', 'B', 'R', 'G'], cardType: 'Legendary Creature - Dragon Avatar', cardTypeIcon: 'creature', timesPlayed: 2900 },
                { id: 'commander-3', scryfallId: 'commander-scryfall-3', name: 'Edgar Markov', cropImage: 'https://cards.test/edgar.jpg', colors: ['W', 'B', 'R'], cardType: 'Legendary Creature - Vampire Knight', cardTypeIcon: 'creature', timesPlayed: 2400 },
                { id: 'commander-4', scryfallId: 'commander-scryfall-4', name: 'Should Not Render', cropImage: 'https://cards.test/extra.jpg', colors: ['G'], cardType: 'Legendary Creature - Elf', cardTypeIcon: 'creature', timesPlayed: 900 },
              ],
              cards: [
                { id: 'card-1', scryfallId: 'card-scryfall-1', name: 'Sol Ring', cropImage: 'https://cards.test/sol-ring.jpg', cardType: 'Artifact', cardTypeIcon: 'artifact', timesPlayed: 3000 },
                { id: 'card-2', scryfallId: 'card-scryfall-2', name: 'Swords to Plowshares', cropImage: 'https://cards.test/stp.jpg', cardType: 'Instant', cardTypeIcon: 'instant', timesPlayed: 2100 },
                { id: 'card-3', scryfallId: 'card-scryfall-3', name: 'Cyclonic Rift', cropImage: 'https://cards.test/rift.jpg', cardType: 'Instant', cardTypeIcon: 'instant', timesPlayed: 2600 },
                { id: 'card-4', scryfallId: 'card-scryfall-4', name: 'Should Not Render', cropImage: 'https://cards.test/extra-card.jpg', cardType: 'Artifact', cardTypeIcon: 'artifact', timesPlayed: 1200 },
              ],
              publicDeckCount: 7,
              precons: [{ id: 'test', name: 'Test precon', setCode: 'TST', colorIdentity: [], canonicalPath: '/community/precons/test/' }],
              decks: Array.from({ length: 7 }, (_, index) => ({
                id: `deck-${index + 1}`,
                name: `Deck ${index + 1}`,
                format: 'commander',
                valid: true,
                cropImage: 'https://cards.test/deck.jpg',
                commanderName: 'Atraxa, Grand Unifier',
                colorIdentity: ['W', 'U', 'B', 'G'],
                updatedAt: '2026-06-26T00:00:00Z',
                likes: index,
                copies: index + 1,
                creatorUserId: 'user-1',
              })),
            })),
          },
        },
        {
          provide: DeckFormatsApi,
          useValue: {
            list: vi.fn().mockReturnValue(of({ data: [] })),
          },
        },
        {
          provide: FriendsApi,
          useValue: {
            search: vi.fn().mockReturnValue(of({
              data: [{
                id: 'user-1',
                username: 'Alber',
                canonicalPath: '/community/users/Alber',
                displayName: 'Alber',
                friendshipStatus: null,
              }],
            })),
          },
        },
        { provide: AuthStore, useValue: { isAuthenticated: signal(true) } },
        { provide: LanguagePreferencesService, useValue: { cardLanguage: () => 'es' } },
        { provide: DeviceProfileService, useValue: { isMobileLayout: signal(false) } },
      ],
    }).compileComponents();
  });

  it('renders the Community home sections', async () => {
    const fixture = TestBed.createComponent(CommunityPageComponent);
    fixture.detectChanges();
    await vi.waitFor(() => expect(fixture.componentInstance.loading()).toBe(false));
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;
    const links = Array.from(element.querySelectorAll<HTMLAnchorElement>('a.top-commanders-link'));

    expect(element.textContent).toContain('Community decks');
    expect(element.textContent).toContain('Discover public decks');
    expect(element.textContent).toContain('(7)');
    expect(element.textContent).toContain('Most played commanders');
    expect(element.textContent).toContain('Most played cards');
    expect(element.textContent).toContain('Based on games played by the community');
    expect(element.textContent).toContain('Search decks');
    expect(element.textContent).toContain(formatTimesPlayed(3000));
    expect(element.textContent).toContain('Legendary Creature');
    expect(element.querySelectorAll('.commander-card')).toHaveLength(7);
    expect(element.textContent).toContain('Preconstructed decks');
    expect(element.querySelector('.preview-link')?.getAttribute('href')).toBe('/community/precons/test');
    expect(element.querySelectorAll('app-deck-list-card')).toHaveLength(6);
    expect(element.textContent).not.toContain('Should Not Render');
    expect(
      Array.from(element.querySelectorAll('.commander-card h3')).map((node) => node.textContent?.trim()),
    ).toEqual([
      'The Ur-Dragon',
      'Edgar Markov',
      'Atraxa, Grand Unifier',
      'Sol Ring',
      'Cyclonic Rift',
      'Swords to Plowshares',
      'Test precon',
    ]);
    expect(links.map((link) => link.getAttribute('href'))).toEqual([
      '/community/top-commanders',
      '/community/top-cards',
      '/community/precons',
    ]);
  });

  it('searches usernames with the friends search service and opens the user canonical route', async () => {
    vi.useFakeTimers();
    const fixture = TestBed.createComponent(CommunityPageComponent);
    const friendsApi = TestBed.inject(FriendsApi);
    const router = TestBed.inject(Router);
    const navigateSpy = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);

    try {
      fixture.detectChanges();
      fixture.componentInstance.updateUserSearch('alber');
      expect(friendsApi.search).not.toHaveBeenCalled();

      await vi.advanceTimersByTimeAsync(250);
      fixture.detectChanges();

      expect(friendsApi.search).toHaveBeenCalledWith('alber');
      const element = fixture.nativeElement as HTMLElement;
      expect(element.textContent).toContain('@Alber');

      element.querySelector<HTMLButtonElement>('.community-username-search__result')?.click();

      expect(navigateSpy).toHaveBeenCalledWith('/community/users/Alber');
    } finally {
      vi.useRealTimers();
    }
  });

  it('does not navigate to an undefined user route when a search result has no username', () => {
    const fixture = TestBed.createComponent(CommunityPageComponent);
    const router = TestBed.inject(Router);
    const navigateSpy = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);

    fixture.componentInstance.openUser({ canonicalPath: null, username: null });

    expect(navigateSpy).not.toHaveBeenCalled();
    expect(fixture.componentInstance.userSearchError()).toBe('community.home.usernameSearchError');
  });

  it('can open legacy user search payloads through their public handle', () => {
    const fixture = TestBed.createComponent(CommunityPageComponent);
    const router = TestBed.inject(Router);
    const navigateSpy = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);

    fixture.componentInstance.openUser({ publicPath: null, username: 'Legacy User' });

    expect(navigateSpy).toHaveBeenCalledWith('/community/users/Legacy-User');
  });

  it('strips the trailing slash from user canonical paths before navigation', () => {
    const fixture = TestBed.createComponent(CommunityPageComponent);
    const router = TestBed.inject(Router);
    const navigateSpy = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);

    fixture.componentInstance.openUser({ canonicalPath: '/community/users/Finetti/', username: 'Finetti' });

    expect(navigateSpy).toHaveBeenCalledWith('/community/users/Finetti');
  });
});
