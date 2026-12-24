import { isLandscapeCardFace } from './card-reading-orientation';

describe('isLandscapeCardFace', () => {
  it('uses the visible face type for transforming battles', () => {
    const card = {
      layout: 'transform',
      typeLine: 'Battle — Siege // Creature — Human',
      cardFaces: [{ typeLine: 'Battle — Siege' }, { typeLine: 'Creature — Human' }],
    };

    expect(isLandscapeCardFace(card)).toBe(true);
    expect(isLandscapeCardFace(card, 1)).toBe(false);
  });

  it('rotates planar and split scans, including raw imported faces', () => {
    expect(isLandscapeCardFace({ layout: 'planar' })).toBe(true);
    expect(isLandscapeCardFace({ layout: 'split', cardFaces: [{ type_line: 'Instant' }] })).toBe(true);
    expect(isLandscapeCardFace({ layout: 'split', typeLine: 'Enchantment — Room' })).toBe(true);
  });

  it('keeps mixed-orientation aftermath and ordinary cards upright', () => {
    expect(isLandscapeCardFace({
      layout: 'split',
      cardFaces: [{ type_line: 'Sorcery' }, { oracle_text: 'Aftermath (Cast this spell only from your graveyard.)' }],
    })).toBe(false);
    expect(isLandscapeCardFace({ layout: 'scheme', typeLine: 'Scheme' })).toBe(false);
    expect(isLandscapeCardFace({ layout: 'modal_dfc', typeLine: 'Land' })).toBe(false);
    expect(isLandscapeCardFace(null)).toBe(false);
  });
});
