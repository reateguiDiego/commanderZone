import { Card } from './card.model';
import { DeckBracketLabel } from './deck-analysis.model';

export type DeckSection = 'main' | 'commander' | 'sideboard' | 'maybeboard';
export type DeckVisibility = 'private' | 'public';
export type DeckFolderVisibility = DeckVisibility;

export interface DeckCard {
  id: string;
  quantity: number;
  section: DeckSection;
  card: Card;
  analysisBadges?: readonly string[];
  showSingleAnalysisBadge?: boolean;
}

export interface Deck {
  id: string;
  activeVersionId?: string | null;
  activeVersionRevision?: number | null;
  name: string;
  format: 'commander' | string;
  valid?: boolean;
  visibility?: DeckVisibility;
  slug?: string | null;
  publicSlug?: string | null;
  canonicalPath?: string | null;
  creatorUserId?: string;
  likes?: number;
  copies?: number;
  bracket?: DeckBracketLabel | null;
  backgroundName?: string;
  sleevesName?: string;
  folderId: string | null;
  commanders?: Card[];
  cards?: DeckCard[];
}

export interface DeckSections {
  commander: DeckCard[];
  main: DeckCard[];
  sideboard: DeckCard[];
  maybeboard: DeckCard[];
  tokens: DeckToken[];
}

export interface DeckSectionCounts {
  commander: number;
  main: number;
  sideboard: number;
  maybeboard: number;
  tokens: number;
  playableTotal: number;
}

export interface DeckSectionsResponse {
  deckId: string;
  sections: DeckSections;
  counts: DeckSectionCounts;
}

export interface DeckTokenSource {
  scryfallId: string;
  name: string;
  section: DeckSection;
}

export interface DeckToken {
  sourceCard: DeckTokenSource;
  token: Card;
  resolved: true;
}

export interface UnresolvedDeckToken {
  sourceCard: DeckTokenSource;
  token: {
    scryfallId: string;
    name: string;
    uri: string | null;
  };
  resolved: false;
}

export interface DeckTokensResponse {
  deckId: string;
  data: DeckToken[];
  unresolved: UnresolvedDeckToken[];
}

export interface DeckEditorTokenReference {
  sourceCard: DeckTokenSource;
  tokenRef: string;
  resolved: true;
}

export interface DeckEditorTokenSnapshot {
  hit: boolean;
  reason: string;
  calculatedAt: string | null;
  deckHash: string;
  cardLanguage: string;
  payloadVersion: string;
  tokenDataVersion: string;
}

export interface DeckEditorTokensResponse {
  deckId: string;
  data: DeckEditorTokenReference[];
  tokens: Record<string, Card>;
  unresolved: UnresolvedDeckToken[];
  snapshot: DeckEditorTokenSnapshot;
}

export interface DeckCardPrintingsResponse {
  deckCardId: string;
  data: Card[];
}

export interface DeckFolder {
  id: string;
  name: string;
  visibility?: DeckFolderVisibility;
}

export interface DeckFormat {
  id: string;
  name: string;
  minCards: number;
  maxCards: number;
  hasCommander: boolean;
}

export interface CommanderValidationEntry {
  code: string;
  title: string;
  detail: string;
  cards: string[];
  deckCardIds?: string[];
}

export interface CommanderValidationCounts {
  total: number;
  commander: number;
  main: number;
  sideboard: number;
  maybeboard: number;
}

export interface CommanderValidationCommander {
  mode: 'single' | 'pair' | 'invalid';
  names: string[];
  colorIdentity: string[];
}

export interface CommanderValidation {
  valid: boolean;
  format: 'commander' | string;
  counts: CommanderValidationCounts;
  commander: CommanderValidationCommander;
  errors: CommanderValidationEntry[];
  warnings: CommanderValidationEntry[];
}
