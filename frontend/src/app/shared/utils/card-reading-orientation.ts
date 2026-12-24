export interface CardReadingSource {
  readonly layout?: string | null;
  readonly typeLine?: string | null;
  readonly oracleText?: string | null;
  readonly cardFaces?: readonly {
    readonly typeLine?: string | null;
    readonly oracleText?: string | null;
    readonly type_line?: string | null;
    readonly oracle_text?: string | null;
  }[] | null;
}

/** Scryfall scans are portrait-shaped even when their text reads sideways. */
export function isLandscapeCardFace(card: CardReadingSource | null | undefined, faceIndex = 0): boolean {
  if (!card) return false;

  const layout = card.layout?.trim().toLowerCase();
  const face = card.cardFaces?.[faceIndex];
  const typeLine = face?.typeLine ?? face?.type_line ?? card.typeLine?.split(/\s*\/\/\s*/)[faceIndex] ?? '';
  const primaryType = typeLine.trim().toLowerCase();

  if (/^(battle|plane|phenomenon)(\s|$)/.test(primaryType)) return true;
  if (layout === 'planar' && !faceIndex) return true;

  // Aftermath cards have a readable portrait half and a sideways half in one scan.
  // Their front half remains upright in the default view.
  if (layout === 'split') {
    const text = [card.oracleText, ...(card.cardFaces ?? []).map((item) => item.oracleText ?? item.oracle_text)].join('\n');
    return !/(^|\n)\s*Aftermath\b/i.test(text);
  }

  return false;
}
