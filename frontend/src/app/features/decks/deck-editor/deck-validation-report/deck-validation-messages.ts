import { CommanderValidationEntry, DeckCard } from '../../../../core/models/deck.model';

const ISSUE_MESSAGES: Readonly<Record<string, string>> = {
  'deck.format.unsupported': 'unsupportedFormat',
  'deck.size.invalid': 'invalidSize',
  'commander.missing': 'missingCommander',
  'commander.invalid': 'invalidCommander',
  'commander.pair_unsupported': 'invalidPair',
  'commander.too_many': 'tooManyCommanders',
  'card.data_insufficient': 'insufficientData',
  'card.commander_banned': 'bannedCard',
  'card.commander_not_legal': 'illegalCard',
  'card.singleton_violation': 'singleton',
  'card.color_identity_violation': 'colorIdentity',
};

export function validationMessageKey(issue: CommanderValidationEntry): string {
  const message = ISSUE_MESSAGES[issue.code] ?? 'unknownIssue';
  return `deckBuilder.deckEditor.validationReport.${message}`;
}

export function validationCardNames(
  issue: CommanderValidationEntry,
  cards: ReadonlyMap<string, DeckCard>,
): string[] {
  const localized = (issue.deckCardIds ?? [])
    .map((id) => cards.get(id)?.card.name)
    .filter((name): name is string => !!name);
  return localized.length ? [...new Set(localized)] : issue.cards;
}
