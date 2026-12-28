import { InjectionToken, Signal } from '@angular/core';
import { Card } from '../../../../core/models/card.model';
import { Deck, DeckToken, UnresolvedDeckToken } from '../../../../core/models/deck.model';
import { HoverListState, OpeningHandCard, CardPreviewState } from '../../models/deck-editor.models';
import { DeckAnalysis } from '../../services/deck-analysis.service';
import type { ManaSourceColor } from '../../utils/deck-mana-source-profiles';

export interface DeckAnalysisMetric {
  readonly label: string;
  readonly count: number;
  readonly cards: readonly string[];
}

export interface DeckAnalysisManaSourceProfile {
  readonly color: 'W' | 'U' | 'B' | 'R' | 'G' | 'C';
  readonly label: string;
  readonly demandCount: number;
  readonly demandPercent: number;
  readonly sourceCount: number;
  readonly sourcePercent: number;
}

export interface DeckAnalysisStore {
  readonly deck: Signal<Deck | null>;
  readonly tokens?: Signal<DeckToken[]>;
  readonly unresolvedTokens?: Signal<UnresolvedDeckToken[]>;
  readonly cachedImageUrls?: Signal<Readonly<Record<string, string | null>>>;
  readonly analysis: Signal<DeckAnalysis>;
  readonly visibleTypeMetrics: Signal<readonly DeckAnalysisMetric[]>;
  readonly visibleUtilityMetrics: Signal<readonly DeckAnalysisMetric[]>;
  readonly manaSourceProfiles: Signal<readonly DeckAnalysisManaSourceProfile[]>;
  readonly manaSourceTotal: Signal<number>;
  readonly manaSourceCardCount: Signal<number>;
  readonly manaSourceDonutBackground: Signal<string>;
  readonly openingHand: Signal<OpeningHandCard[]>;
  readonly hoverList: Signal<HoverListState | null>;
  readonly cardPreview: Signal<CardPreviewState | null>;
  curveManaValueLabel(manaValue: number): string;
  manaSourceCards(color: ManaSourceColor): readonly string[];
  showHoverList(event: Pick<MouseEvent, 'clientX' | 'clientY'>, title: string, items: readonly string[], manaSymbol?: string): void;
  showCurveHoverList(event: Pick<MouseEvent, 'clientX' | 'clientY'>, manaValue: number): void;
  pinHoverList(owner: symbol): void;
  moveHoverList(event: MouseEvent): void;
  hideHoverList(): void;
  scheduleHideHoverList(): void;
  cancelHideHoverList(): void;
  drawOpeningHand(): void;
  showCardPreview(event: MouseEvent, card: Card): void;
  moveCardPreview(event: MouseEvent): void;
  hideCardPreview(): void;
  displayCardName(card: Card): string;
  imageUrl(card: Card): string | null;
}

export const DECK_ANALYSIS_STORE = new InjectionToken<DeckAnalysisStore>('DECK_ANALYSIS_STORE');
