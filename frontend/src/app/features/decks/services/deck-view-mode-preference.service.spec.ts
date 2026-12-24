import { TestBed } from '@angular/core/testing';
import { DeckViewModePreferenceService } from './deck-view-mode-preference.service';

describe('DeckViewModePreferenceService', () => {
  const storageKey = 'community.deckViewer.viewMode';

  const clearPreference = () => {
    localStorage.removeItem(storageKey);
    sessionStorage.removeItem(storageKey);
  };

  beforeEach(clearPreference);
  afterEach(clearPreference);

  it('shares and remembers the selected view mode across sessions', () => {
    const preference = TestBed.inject(DeckViewModePreferenceService);
    expect(preference.mode()).toBeNull();

    preference.remember('spoiler');

    expect(TestBed.inject(DeckViewModePreferenceService).mode()).toBe('spoiler');
    expect(localStorage.getItem(storageKey)).toBe('spoiler');

    TestBed.resetTestingModule();
    expect(TestBed.inject(DeckViewModePreferenceService).mode()).toBe('spoiler');
  });

  it('migrates the previous session preference to local storage', () => {
    sessionStorage.setItem(storageKey, 'spoiler');

    expect(TestBed.inject(DeckViewModePreferenceService).mode()).toBe('spoiler');
    expect(localStorage.getItem(storageKey)).toBe('spoiler');
    expect(sessionStorage.getItem(storageKey)).toBeNull();
  });

  it('prefers the local value when both stores contain a preference', () => {
    localStorage.setItem(storageKey, 'text');
    sessionStorage.setItem(storageKey, 'spoiler');

    expect(TestBed.inject(DeckViewModePreferenceService).mode()).toBe('text');
  });

  it('ignores unrecognized stored values', () => {
    localStorage.setItem(storageKey, 'invalid');
    sessionStorage.setItem(storageKey, 'invalid');

    expect(TestBed.inject(DeckViewModePreferenceService).mode()).toBeNull();
  });
});
