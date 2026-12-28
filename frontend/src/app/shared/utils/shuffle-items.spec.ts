import { shuffleItems } from './shuffle-items';

describe('shuffleItems', () => {
  it('shuffles a copy without changing the original', () => {
    const items = [1, 2, 3];
    expect(shuffleItems(items, () => 0)).toEqual([2, 3, 1]);
    expect(items).toEqual([1, 2, 3]);
  });
});
