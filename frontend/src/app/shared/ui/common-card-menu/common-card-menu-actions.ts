import type { CommonCardMenuAction } from './common-card-menu.component';

export const CARD_MENU_ACTIONS = [
  { id: 'details', label: 'deckBuilder.cards.cardSearch.actions.showDetails', icon: 'eye' },
  { id: 'addToDeck', label: 'deckBuilder.cards.cardSearch.actions.addToDeck', icon: 'plus' },
  { id: 'rulings', label: 'deckBuilder.cards.cardSearch.actions.showRulings', icon: 'scroll-text' },
  { id: 'printings', label: 'deckBuilder.cards.cardSearch.actions.viewPrintings', icon: 'image' },
] as const satisfies readonly CommonCardMenuAction[];
