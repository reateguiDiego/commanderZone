import type { ColorProfileEntry } from '../services/deck-analysis.service';

export type ManaColor = 'W' | 'U' | 'B' | 'R' | 'G';
export type ManaSourceColor = ManaColor | 'C';

const SOURCE_COLORS: readonly ManaSourceColor[] = ['W', 'U', 'B', 'R', 'G', 'C'];
const SOURCE_LABELS: Record<ManaSourceColor, string> = {
  W: 'White',
  U: 'Blue',
  B: 'Black',
  R: 'Red',
  G: 'Green',
  C: 'Colorless',
};

export function manaSourceProfilesForIdentity(
  sourceCounts: Readonly<Record<ManaSourceColor, number>>,
  demandProfiles: readonly ColorProfileEntry[],
  identity: readonly ManaColor[],
) {
  // Colorless mana is useful for every identity and has no color identity of its own.
  const colors = SOURCE_COLORS.filter((color) => color === 'C' || identity.includes(color));
  const sourceTotal = colors.reduce((total, color) => total + sourceCounts[color], 0);
  const demandTotal = demandProfiles
    .filter((profile) => colors.includes(profile.color))
    .reduce((total, profile) => total + profile.count, 0);

  return colors.map((color) => {
    const demandCount = demandProfiles.find((profile) => profile.color === color)?.count ?? 0;
    const sourceCount = sourceCounts[color];
    return {
      color,
      label: SOURCE_LABELS[color],
      demandCount,
      demandPercent: demandTotal > 0 ? Math.round((demandCount / demandTotal) * 100) : 0,
      sourceCount,
      sourcePercent: sourceTotal > 0 ? Math.round((sourceCount / sourceTotal) * 100) : 0,
    };
  }).filter((profile) => profile.demandCount > 0 || profile.sourceCount > 0);
}
