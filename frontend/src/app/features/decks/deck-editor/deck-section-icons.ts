const DECK_SECTION_LUCIDE_ICONS: Readonly<Record<string, string>> = {
  cosmetics: 'palette',
  sideboard: 'library',
  considering: 'bookmark-plus',
  tokens: 'sparkles',
};

export function deckSectionLucideIcon(groupId: string): string | null {
  return DECK_SECTION_LUCIDE_ICONS[groupId] ?? null;
}
