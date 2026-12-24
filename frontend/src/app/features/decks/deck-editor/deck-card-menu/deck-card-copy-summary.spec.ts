import { copySummaryTranslationKey } from './deck-card-copy-summary';

describe('copySummaryTranslationKey', () => {
  it('selects singular and plural forms', () => {
    expect(copySummaryTranslationKey(1, 'en')).toBe('common.ui.copySummaryOne');
    expect(copySummaryTranslationKey(2, 'en')).toBe('common.ui.copySummary');
  });

  it('handles Russian plural categories', () => {
    expect(copySummaryTranslationKey(21, 'ru')).toBe('common.ui.copySummaryOne');
    expect(copySummaryTranslationKey(22, 'ru')).toBe('common.ui.copySummaryFew');
    expect(copySummaryTranslationKey(25, 'ru')).toBe('common.ui.copySummary');
  });

  it('uses the single form for Japanese and Chinese', () => {
    expect(copySummaryTranslationKey(1, 'ja')).toBe('common.ui.copySummary');
    expect(copySummaryTranslationKey(2, 'zh-hans')).toBe('common.ui.copySummary');
  });
});
