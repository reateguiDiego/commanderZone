import { DeckSection } from './deck.model';

export interface DeckVersion {
  id: string;
  name: string;
  isDraft?: boolean;
  revision: number;
  changeCount: number;
  createdAt: string;
  updatedAt: string;
}

export interface DeckVersionsResponse {
  activeVersionId: string;
  versions: DeckVersion[];
}

export interface DeckVersionDelta {
  i: string;
  s: DeckSection;
  b: number;
  a: number;
}

export interface DeckVersionChange {
  id: string;
  at: string;
  kind: 'edit' | 'import' | 'restore';
  cards: DeckVersionDelta[];
}

export interface DeckVersionDetail {
  version: DeckVersion;
  changes: DeckVersionChange[];
  cardNames: Record<string, string>;
}
