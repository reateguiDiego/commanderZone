import { DOCUMENT, isPlatformBrowser } from '@angular/common';
import { Injectable, PLATFORM_ID, inject, signal } from '@angular/core';
import { type DeckEditorViewMode } from '../models/deck-editor.models';

// Reuse the existing key when migrating the Community preference.
const VIEW_MODE_STORAGE_KEY = 'community.deckViewer.viewMode';
type PreferenceStorage = 'localStorage' | 'sessionStorage';

@Injectable({ providedIn: 'root' })
export class DeckViewModePreferenceService {
  private readonly documentRef = inject(DOCUMENT);
  private readonly isBrowser = isPlatformBrowser(inject(PLATFORM_ID));
  private readonly preferredMode = signal<DeckEditorViewMode | null>(this.readPreference());

  readonly mode = this.preferredMode.asReadonly();

  remember(mode: DeckEditorViewMode): void {
    this.preferredMode.set(mode);
    try {
      this.storage('localStorage')?.setItem(VIEW_MODE_STORAGE_KEY, mode);
    } catch {
      // The in-memory preference remains available when storage is blocked.
    }
  }

  private readPreference(): DeckEditorViewMode | null {
    const localMode = this.readMode('localStorage');
    if (localMode) return localMode;

    const sessionMode = this.readMode('sessionStorage');
    if (sessionMode) {
      try {
        const localStorage = this.storage('localStorage');
        if (localStorage) {
          localStorage.setItem(VIEW_MODE_STORAGE_KEY, sessionMode);
          this.storage('sessionStorage')?.removeItem(VIEW_MODE_STORAGE_KEY);
        }
      } catch {
        // Keep the session preference if persistent storage is unavailable.
      }
    }
    return sessionMode;
  }

  private readMode(storage: PreferenceStorage): DeckEditorViewMode | null {
    try {
      const mode = this.storage(storage)?.getItem(VIEW_MODE_STORAGE_KEY);
      return mode === 'text' || mode === 'spoiler' ? mode : null;
    } catch {
      return null;
    }
  }

  private storage(storage: PreferenceStorage): Storage | null {
    return this.isBrowser ? this.documentRef.defaultView?.[storage] ?? null : null;
  }
}
