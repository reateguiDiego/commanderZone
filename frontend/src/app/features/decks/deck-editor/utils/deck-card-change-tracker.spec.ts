import { type Card } from '../../../../core/models/card.model';
import { type DeckCard } from '../../../../core/models/deck.model';
import { type DeckCardGroup } from '../../models/deck-editor.models';
import { DeckCardChangeTracker } from './deck-card-change-tracker';

describe('DeckCardChangeTracker', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it('marks changes after the initial snapshot and expires them after the display period', () => {
    vi.useFakeTimers();
    const phases = vi.fn();
    const tracker = new DeckCardChangeTracker(phases);
    tracker.track([group(1)]);
    expect(tracker.recentlyUpdatedEntryIds().size).toBe(0);

    tracker.track([group(2)]);
    vi.advanceTimersByTime(0);
    expect(tracker.recentlyUpdatedEntryIds().has('entry')).toBe(true);

    vi.advanceTimersByTime(9_000);
    tracker.track([group(3)]);
    vi.advanceTimersByTime(0);
    vi.advanceTimersByTime(1_000);
    expect(tracker.recentlyUpdatedEntryIds().has('entry')).toBe(true);

    vi.advanceTimersByTime(9_000);
    expect(tracker.recentlyUpdatedEntryIds().size).toBe(0);
    expect(phases).toHaveBeenCalledWith('entry', 'expired');
    tracker.destroy();
  });
});

function group(quantity: number): DeckCardGroup {
  const card: Card = {
    id: 'card', scryfallId: 'card', name: 'Forest', manaCost: null, typeLine: 'Land',
    oracleText: null, colors: [], colorIdentity: ['G'], legalities: {}, imageUris: {},
    layout: 'normal', commanderLegal: true, set: null, collectorNumber: null,
  };
  const entry: DeckCard = { id: 'entry', quantity, section: 'main', card };
  return { id: 'land', title: 'Land', cards: [entry], quantity };
}
