import { DeckVersionChange } from '../../../../core/models/deck-version.model';
import { getRestorableChangeIds, restoreChangePreview } from './deck-version-changes';

describe('restoreChangePreview', () => {
  const changes: DeckVersionChange[] = [
    { id: 'new', at: '', kind: 'edit', cards: [{ i: 'a', s: 'main', b: 2, a: 3 }, { i: 'b', s: 'main', b: 0, a: 1 }] },
    { id: 'old', at: '', kind: 'edit', cards: [{ i: 'a', s: 'main', b: 1, a: 2 }, { i: 'b', s: 'main', b: 1, a: 0 }] },
  ];

  it('summarizes the net undo through the selected change', () => {
    expect(restoreChangePreview(changes, 'old')).toEqual([{ i: 'a', s: 'main', b: 3, a: 1 }]);
    expect(restoreChangePreview(changes, 'new')).toEqual([
      { i: 'a', s: 'main', b: 3, a: 2 }, { i: 'b', s: 'main', b: 1, a: 0 },
    ]);
    expect(restoreChangePreview(changes, 'missing')).toEqual([]);
  });

  it('disables restore points whose later changes cancel out', () => {
    expect([...getRestorableChangeIds(changes)]).toEqual(['new', 'old']);
    const reverted: DeckVersionChange[] = [
      { id: 'undo', at: '', kind: 'edit', cards: [{ i: 'a', s: 'main', b: 2, a: 1 }] },
      { id: 'add', at: '', kind: 'edit', cards: [{ i: 'a', s: 'main', b: 1, a: 2 }] },
    ];
    expect([...getRestorableChangeIds(reverted)]).toEqual(['undo']);
    expect(restoreChangePreview(reverted, 'add')).toEqual([]);
  });
});
