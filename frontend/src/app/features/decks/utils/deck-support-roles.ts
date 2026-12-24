import type { Card } from '../../../core/models/card.model';

export type DeckSupportRole = 'tutor' | 'recursion' | 'protection';

// Oracle text uses English rules terminology. Printed card names can be localized.
export function classifyDeckSupportRoles(card: Card): ReadonlySet<DeckSupportRole> {
  const text = card.oracleText?.trim()
    || card.cardFaces?.map((face) => face.oracleText ?? '').join('\n')
    || '';
  const sentences = text.toLowerCase().split(/\n|(?<=[.!?])\s+/);
  const roles = new Set<DeckSupportRole>();

  for (const sentence of sentences) {
    if (isTutor(sentence)) {
      roles.add('tutor');
    }
    if (isRecursion(sentence)) {
      roles.add('recursion');
    }
    if (isProtection(sentence)) {
      roles.add('protection');
    }
  }

  return roles;
}

function isTutor(text: string): boolean {
  const search = text.match(/search your library for ([^,.;]+)/)?.[1];
  if (!search || !/\bcards?\b/.test(search)) {
    return false;
  }

  // Land-only searches are mana ramp or fixing.
  return !/\bland cards?\b/.test(search) ||
    /\b(creature|artifact|enchantment|instant|sorcery|planeswalker|battle)\b/.test(search);
}

function isRecursion(text: string): boolean {
  return /\b(?:cast|play)\b[^.]*\bfrom (?:your|a|the|their|target player's) graveyard\b/.test(text)
    || /\b(?:return|put)\b[^.]*\bfrom (?:your|a|the|their|target player's) graveyards?\b[^.]*\b(?:to|into|onto) (?:your|their|the|its owner's) (?:hand|battlefield|(?:top|bottom) of (?:your|their|the|its owner's) library)\b/.test(text);
}

function isProtection(text: string): boolean {
  if (/\b(?:loses?|without|can't have|cannot have|can't gain|cannot gain)\b/.test(text)) {
    return false;
  }
  return /\b(?:hexproof|indestructible|protection from|phases? out|regenerate)\b/.test(text)
    || /\bcounter target spell that targets\b/.test(text);
}
