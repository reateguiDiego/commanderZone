import type { LocaleCode } from '../../../../core/localization/locale-config';
import type { DeckSection } from '../../../../core/models/deck.model';

export const COPY_SUMMARY_SECTIONS: Record<DeckSection, string> = {
  main: 'common.ui.copySummarySection.main',
  commander: 'common.ui.copySummarySection.commander',
  sideboard: 'common.ui.copySummarySection.sideboard',
  maybeboard: 'common.ui.copySummarySection.maybeboard',
};

const pluralRules = new Map<LocaleCode, Intl.PluralRules>();

export function copySummaryTranslationKey(quantity: number, locale: LocaleCode): string {
  let rules = pluralRules.get(locale);
  if (!rules) {
    rules = new Intl.PluralRules(locale);
    pluralRules.set(locale, rules);
  }

  const category = rules.select(quantity);
  if (category === 'one') return 'common.ui.copySummaryOne';
  if (category === 'few') return 'common.ui.copySummaryFew';
  return 'common.ui.copySummary';
}
