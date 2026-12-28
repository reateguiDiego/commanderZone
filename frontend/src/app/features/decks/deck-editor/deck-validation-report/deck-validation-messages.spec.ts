import { DeckCard } from '../../../../core/models/deck.model';
import { validationCardNames, validationMessageKey } from './deck-validation-messages';

describe('validationMessageKey', () => {
  it('maps every server construction error to a translation', () => {
    const codes = [
      'deck.format.unsupported', 'deck.size.invalid', 'commander.missing',
      'commander.invalid', 'commander.pair_unsupported', 'commander.too_many',
      'card.data_insufficient', 'card.commander_banned', 'card.commander_not_legal',
      'card.singleton_violation', 'card.color_identity_violation',
    ];

    for (const code of codes) {
      expect(validationMessageKey({ code, title: '', detail: '', cards: [] }))
        .toMatch(/^deckBuilder\.deckEditor\.validationReport\.(?!unknownIssue$)/);
    }
  });

  it('uses a translated fallback for an unknown server code', () => {
    expect(validationMessageKey({ code: 'new.rule', title: '', detail: '', cards: [] }))
      .toBe('deckBuilder.deckEditor.validationReport.unknownIssue');
  });

  it('uses the selected card language for affected entries', () => {
    const card = { id: 'entry-1', section: 'main', quantity: 1, card: { name: 'Anillo solar' } } as DeckCard;
    const issue = { code: 'card.commander_banned', title: '', detail: '', cards: ['Sol Ring'], deckCardIds: ['entry-1'] };
    expect(validationCardNames(issue, new Map([[card.id, card]]))).toEqual(['Anillo solar']);
    expect(validationCardNames(issue, new Map())).toEqual(['Sol Ring']);
  });
});
