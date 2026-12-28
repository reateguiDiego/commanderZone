import type { BasicChartDefinition } from '../../../../../shared/charts/basic-chart.model';
import type { DeckAnalysisManaSourceProfile } from '../deck-analysis-store.token';
import type { ManaSourceColor } from '../../../utils/deck-mana-source-profiles';

const MANA_COLORS: Record<DeckAnalysisManaSourceProfile['color'], string> = {
  W: '#f1ebac',
  U: '#9fc4ec',
  B: '#a69a9f',
  R: '#e29a79',
  G: '#8fbe78',
  C: '#d8d8d8',
};

const MANA_TITLES: Record<ManaSourceColor, string> = {
  W: 'common.ui.whiteMana',
  U: 'common.ui.blueMana',
  B: 'common.ui.blackMana',
  R: 'common.ui.redMana',
  G: 'common.ui.greenMana',
  C: 'common.ui.colorlessMana',
};

export function manaSourceSlices(profiles: readonly DeckAnalysisManaSourceProfile[]) {
  const total = profiles.reduce((sum, profile) => sum + profile.sourceCount, 0);
  let position = 0;
  return profiles.filter((profile) => profile.sourceCount > 0).map((profile) => {
    const start = position;
    const size = profile.sourceCount / total * 100;
    position += size;
    return { ...profile, start, size, title: MANA_TITLES[profile.color] };
  });
}

export function manaSourceChart(profiles: readonly DeckAnalysisManaSourceProfile[]): BasicChartDefinition {
  const sources = profiles.filter((profile) => profile.sourceCount > 0);
  return {
    type: 'doughnut',
    labels: sources.map((profile) => profile.color),
    series: [{
      label: 'sources',
      values: sources.map((profile) => profile.sourceCount),
      color: sources.map((profile) => MANA_COLORS[profile.color]),
    }],
    doughnutCutout: '72%',
    showLegend: false,
    showTooltip: false,
  };
}

export function manaSourceFallback(profiles: readonly DeckAnalysisManaSourceProfile[]): string {
  const total = profiles.reduce((sum, profile) => sum + profile.sourceCount, 0);
  if (!total) return 'rgb(var(--cz-text-rgb) / 8%)';

  let position = 0;
  const stops = profiles.filter((profile) => profile.sourceCount > 0).map((profile) => {
    const start = position;
    position += profile.sourceCount / total * 100;
    return `${MANA_COLORS[profile.color]} ${start}% ${position}%`;
  });
  return `conic-gradient(${stops.join(', ')})`;
}

export function manaBalanceRange(profile: DeckAnalysisManaSourceProfile) {
  return {
    start: Math.min(profile.sourcePercent, profile.demandPercent),
    width: Math.abs(profile.sourcePercent - profile.demandPercent),
  };
}
