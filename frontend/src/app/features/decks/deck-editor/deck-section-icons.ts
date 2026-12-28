const DECK_SECTION_TYPE_ICONS: Readonly<Record<string, string>> = {
  artifact: 'artifact',
  battle: 'battle',
  commander: 'commander',
  creature: 'creature',
  enchantment: 'enchantment',
  instant: 'instant',
  land: 'land',
  planeswalker: 'planeswalker',
  saga: 'saga',
  sorcery: 'sorcery',
};

const DECK_SECTION_LUCIDE_ICONS: Readonly<Record<string, string>> = {
  cosmetics: 'palette',
  sideboard: 'library',
  considering: 'bookmark-plus',
  tokens: 'sparkles',
};

export function deckSectionTypeIcon(groupId: string): string | null {
  return DECK_SECTION_TYPE_ICONS[groupId] ?? null;
}

export function deckSectionLucideIcon(groupId: string): string | null {
  return DECK_SECTION_LUCIDE_ICONS[groupId] ?? null;
}
