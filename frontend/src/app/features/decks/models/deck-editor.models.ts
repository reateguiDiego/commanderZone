import { Card } from '../../../core/models/card.model';
import { DeckCard, DeckSection, DeckToken, DeckTokenSource, UnresolvedDeckToken } from '../../../core/models/deck.model';

export type DeckEditorTab = 'analysis' | 'missing' | 'history';
export type DeckValidationStatus = 'idle' | 'ready' | 'unavailable';
export type DeckEditorViewMode = 'text' | 'spoiler';

export interface MissingCardItem {
  name: string;
  quantity: number;
  section: DeckSection;
  watched: boolean;
}

export interface MissingSearchResult {
  name: string;
  cards: Card[];
}

export interface ImportStats {
  parsedCards: number;
  importedCards: number;
  missingCards: number;
  invalidSize: number | null;
}

export type DeckImportResult =
  | { readonly kind: 'success'; readonly stats: ImportStats; readonly missing: readonly string[] }
  | { readonly kind: 'error'; readonly message: string };

export interface DeckCosmeticsUpdate {
  readonly backgroundName?: string;
  readonly sleevesName?: string;
}

export interface DeckCardGroup {
  id: string;
  title: string;
  titleManaSymbols?: readonly string[];
  cards: DeckCard[];
  quantity: number;
  detail?: string;
  tokens?: DeckToken[];
  unresolvedTokens?: UnresolvedDeckToken[];
  tokenGroups?: DeckTokenGroup<Card>[];
  unresolvedTokenGroups?: DeckTokenGroup<UnresolvedDeckToken['token']>[];
}

export interface DeckTokenGroup<T> {
  readonly id: string;
  readonly token: T;
  readonly sources: DeckTokenSource[];
}

export interface DeckCosmeticsSectionState {
  readonly backgroundName: string | null;
  readonly sleevesName: string | null;
  readonly saving: boolean;
}

export interface DeckCardColumn {
  id: string;
  groups: DeckCardGroup[];
}

export interface CardPreviewState {
  card: Card;
  imageUrl: string | null;
  top: number;
  left: number;
}

export interface PointerPosition {
  x: number;
  y: number;
}

export interface HoverListState {
  title: string;
  items: string[];
  sections?: HoverListSection[];
  manaSymbol?: string;
  pinnedBy?: symbol;
  pointerX: number;
  pointerY: number;
}

export interface HoverListSection {
  title: string;
  items: string[];
}

export interface CardMenuState {
  entryId: string;
  top: number;
  left: number;
  amount: number;
  showImagePreview: boolean;
}

export interface OpeningHandCard {
  id: string;
  card: Card;
  name: string;
  typeLine: string | null;
  manaCost: string | null;
  imageUrl: string | null;
}

export interface PrintVersionGroup {
  title: string;
  cards: Card[];
}
