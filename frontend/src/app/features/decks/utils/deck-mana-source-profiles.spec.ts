import { manaSourceProfilesForIdentity } from './deck-mana-source-profiles';

describe('manaSourceProfilesForIdentity', () => {
  it('excludes colors outside the identity from both percentages', () => {
    const profiles = manaSourceProfilesForIdentity(
      { W: 6, U: 10, B: 0, R: 0, G: 0, C: 2 },
      [
        { color: 'W', count: 3, percent: 30 },
        { color: 'U', count: 6, percent: 60 },
        { color: 'C', count: 1, percent: 10 },
      ],
      ['W'],
    );

    expect(profiles.map((profile) => profile.color)).toEqual(['W', 'C']);
    expect(profiles.map((profile) => profile.sourcePercent)).toEqual([75, 25]);
    expect(profiles.map((profile) => profile.demandPercent)).toEqual([75, 25]);
  });

  it('keeps colorless sources for a colorless identity', () => {
    const profiles = manaSourceProfilesForIdentity(
      { W: 3, U: 0, B: 0, R: 0, G: 0, C: 2 },
      [],
      [],
    );

    expect(profiles.map((profile) => profile.color)).toEqual(['C']);
    expect(profiles[0].sourcePercent).toBe(100);
  });
});
