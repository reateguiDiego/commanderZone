import { signal } from '@angular/core';
import { type DeckSection } from '../../../../core/models/deck.model';
import { type DeckCardGroup } from '../../models/deck-editor.models';

const CHANGE_DURATION_MS = 10_000;
export const DECK_CARD_CHANGE_EXIT_MS = 420;

interface TrackedCard {
  readonly quantity: number;
  readonly section: DeckSection;
}

type ChangePhase = 'reset' | 'enter' | 'exit' | 'expired';

export class DeckCardChangeTracker {
  private readonly updatedIds = signal<ReadonlySet<string>>(new Set());
  private readonly timers = new Map<string, Set<ReturnType<typeof setTimeout>>>();
  private previous: Map<string, TrackedCard> | null = null;

  readonly recentlyUpdatedEntryIds = this.updatedIds.asReadonly();

  constructor(
    private readonly onPhase?: (entryId: string, phase: ChangePhase) => void,
    private readonly includeCommanders = false,
  ) {}

  track(groups: readonly DeckCardGroup[]): void {
    const current = new Map<string, TrackedCard>();
    for (const group of groups) {
      if (!this.includeCommanders && group.id === 'commander') {
        continue;
      }
      for (const entry of group.cards) {
        current.set(entry.id, { quantity: entry.quantity, section: entry.section });
      }
    }

    if (this.previous) {
      for (const [id, card] of current) {
        const previous = this.previous.get(id);
        if (!previous || previous.quantity !== card.quantity || previous.section !== card.section) {
          this.restart(id);
        }
      }
    }
    this.previous = current;
  }

  destroy(): void {
    for (const id of this.timers.keys()) {
      this.clearTimers(id);
    }
  }

  private restart(id: string): void {
    this.clearTimers(id);
    this.onPhase?.(id, 'reset');
    this.remove(id);

    const timers = new Set<ReturnType<typeof setTimeout>>();
    this.timers.set(id, timers);
    const start = setTimeout(() => {
      if (this.timers.get(id) !== timers) {
        return;
      }
      timers.delete(start);
      this.updatedIds.update((ids) => new Set(ids).add(id));
      this.onPhase?.(id, 'enter');
      timers.add(setTimeout(() => this.onPhase?.(id, 'exit'), CHANGE_DURATION_MS - DECK_CARD_CHANGE_EXIT_MS));
      timers.add(setTimeout(() => {
        this.remove(id);
        this.onPhase?.(id, 'expired');
        this.timers.delete(id);
      }, CHANGE_DURATION_MS));
    }, 0);
    timers.add(start);
  }

  private remove(id: string): void {
    this.updatedIds.update((ids) => {
      if (!ids.has(id)) {
        return ids;
      }
      const next = new Set(ids);
      next.delete(id);
      return next;
    });
  }

  private clearTimers(id: string): void {
    for (const timer of this.timers.get(id) ?? []) {
      clearTimeout(timer);
    }
    this.timers.delete(id);
  }
}
