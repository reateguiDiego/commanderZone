import { RuntimeTranslatePipe } from '../../../../../core/localization/runtime-translate.pipe';
import {
  ChangeDetectionStrategy,
  Component,
  EventEmitter,
  Input,
  OnChanges,
  OnDestroy,
  Output,
  SimpleChanges,
  computed,
  inject,
  signal,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { LucideAngularModule } from 'lucide-angular';
import { firstValueFrom } from 'rxjs';
import { CARD_SEARCH_LIMIT, CardsApi } from '../../../../../core/api/cards.api';
import { DecksApi } from '../../../../../core/api/decks.api';
import { Card } from '../../../../../core/models/card.model';
import { DeckToken } from '../../../../../core/models/deck.model';
import { AppModalComponent } from '../../../../../shared/ui/app-modal/app-modal.component';
import { PrettyScrollDirective } from '../../../../../shared/ui/pretty-scroll/pretty-scroll.directive';
import { filterDistinctCardsByQuery } from '../../../../../shared/utils/card-search';
import { GameXQuantityStepperComponent } from '../game-x-quantity-stepper/game-x-quantity-stepper.component';
import { PreloadCardAlternateFaceDirective } from '../../../../../shared/directives/preload-card-alternate-face.directive';
import { GameScheduledImageDirective } from '../../directives/game-scheduled-image.directive';
import { isTheRingCard } from '../../utils/gameplay-card-kind';
import { basicPlaytestCard, localCardId } from '../../../playtest/playtest-deck';
import { type DetachedCardPreviewRequest, previewRectFromElement } from '../../models/card-preview.model';
import { cardPreviewInstance } from '../../utils/card-preview-instance';

export type GameplayCardSearchKind = 'token' | 'emblem' | 'dungeon';

export type GameplayCardSearchSelection =
  | { readonly kind: 'token'; readonly card: Card; readonly quantity: number }
  | { readonly kind: 'emblem' | 'dungeon'; readonly card: Card };

const MIN_TOKEN_QUANTITY = 1;
const MAX_TOKEN_QUANTITY = 20;
const SEARCH_DEBOUNCE_MS = 320;
const THE_RING_SEARCH_QUERY = 'the ring';

interface TranslationLabel {
  readonly key: string;
  readonly params?: Record<string, unknown>;
}

@Component({
  selector: 'app-token-search-modal',
  imports: [
    RuntimeTranslatePipe,
    FormsModule,
    LucideAngularModule,
    AppModalComponent,
    PrettyScrollDirective,
    GameXQuantityStepperComponent,
    GameScheduledImageDirective,
    PreloadCardAlternateFaceDirective,
  ],
  templateUrl: './token-search-modal.component.html',
  styleUrl: './token-search-modal.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TokenSearchModalComponent implements OnChanges, OnDestroy {
  private readonly decksApi = inject(DecksApi);
  private readonly cardsApi = inject(CardsApi);

  readonly deckTokens = signal<DeckToken[]>([]);
  readonly searchResults = signal<Card[]>([]);
  readonly query = signal('');
  readonly loadingDeck = signal(false);
  readonly searching = signal(false);
  readonly error = signal<string | null>(null);
  readonly quantity = signal(MIN_TOKEN_QUANTITY);
  private readonly localCards = signal<readonly Card[]>([]);
  readonly showingSearchResults = computed(() => this.query().trim().length >= 2);
  readonly isTheRingSearch = computed(
    () => this.kind === 'token' && normalizeSearchQuery(this.query()) === THE_RING_SEARCH_QUERY,
  );
  readonly showingDeckTokens = computed(
    () => this.kind === 'token' && !this.showingSearchResults(),
  );
  readonly deckTokenCards = computed(() => {
    if (this.localOnly) return [...this.localCards()];
    const seen = new Set<string>();

    return this.deckTokens()
      .map((entry) => entry.token)
      .filter((card) => {
        if (isTheRingCard(card)) {
          return false;
        }

        if (seen.has(card.scryfallId)) {
          return false;
        }

        seen.add(card.scryfallId);
        return true;
      });
  });
  readonly displayCards = computed(() =>
    this.showingSearchResults()
      ? this.searchResults()
      : this.kind === 'token'
        ? this.deckTokenCards()
        : this.searchResults(),
  );

  @Input() open = false;
  @Input() showWindowAction = false;
  @Input() windowActionMode: 'open' | 'return' = 'open';
  @Output() windowRequested = new EventEmitter<void>();
  @Input() kind: GameplayCardSearchKind = 'token';
  @Input() deckId: string | null = null;
  @Input() pending = false;
  @Input() localOnly = false;
  @Input() localTokens: readonly Card[] = [];
  @Input() previewEnabled = false;

  @Output() cardSelected = new EventEmitter<GameplayCardSearchSelection>();
  @Output() closed = new EventEmitter<void>();
  @Output() previewRequested = new EventEmitter<DetachedCardPreviewRequest>();
  @Output() previewHidden = new EventEmitter<void>();

  showCardPreview(event: MouseEvent, card: Card): void {
    if (!this.previewEnabled) return;
    const target = event.currentTarget as Element | null;
    this.previewRequested.emit({
      preview: { card: cardPreviewInstance(card), playerId: '', zone: 'battlefield', sourceRect: previewRectFromElement(target) },
      viewport: target?.ownerDocument.defaultView ?? null,
    });
  }

  private searchTimeout: ReturnType<typeof setTimeout> | null = null;
  private searchVersion = 0;
  private loadedDeckId: string | null = null;

  ngOnChanges(changes: SimpleChanges): void {
    if (changes['localTokens'] || changes['localOnly']) this.localCards.set(this.localTokens);
    if (changes['open'] && !this.open) {
      this.resetSearch();
      return;
    }

    if (!this.open) {
      return;
    }

    if (changes['kind']) {
      this.resetSearch();
    }

    if (this.kind === 'token' && !this.localOnly && (changes['deckId'] || changes['open'] || changes['kind'])) {
      void this.loadDeckTokens();
    }
  }

  ngOnDestroy(): void {
    this.clearSearchTimeout();
  }

  onQueryInput(value: string): void {
    if (this.pending) {
      return;
    }

    this.query.set(value);
    this.clearSearchTimeout();

    const trimmed = value.trim();
    const version = ++this.searchVersion;
    if (this.localOnly) {
      this.searching.set(false);
      this.error.set(null);
      this.searchResults.set(this.kind === 'token'
        ? filterDistinctCardsByQuery([...this.localCards()], trimmed) : []);
      return;
    }
    if (this.isTheRingSearch()) {
      this.searchResults.set([]);
      this.searching.set(false);
      this.error.set(null);
      return;
    }

    if (trimmed.length < 2) {
      if (this.kind === 'token') {
        this.searchResults.set([]);
        this.searching.set(false);
        this.error.set(null);
        return;
      }

      this.error.set(null);
      this.searchResults.set([]);
      this.searching.set(false);
      return;
    }

    this.searching.set(true);
    this.error.set(null);
    this.searchTimeout = setTimeout(() => {
      if (this.kind === 'token') {
        void this.searchTokens(trimmed, version);
        return;
      }

      void this.searchGameplayCards(trimmed, version, this.kind);
    }, SEARCH_DEBOUNCE_MS);
  }

  selectCard(card: Card): void {
    if (this.pending) {
      return;
    }

    if (this.kind === 'token') {
      this.cardSelected.emit({ kind: 'token', card, quantity: this.quantity() });
      return;
    }

    this.cardSelected.emit({ kind: this.kind, card });
  }

  createLocalCard(): void {
    const name = this.query().trim();
    if (!this.localOnly || this.pending || !name) return;
    const card = basicPlaytestCard(name, 'local-' + localCardId());
    this.selectCard({ ...card, typeLine: this.kind === 'token' ? 'Token' : this.kind === 'emblem' ? 'Emblem' : 'Dungeon' });
  }

  onQuantityInput(value: string | number): void {
    this.quantity.set(this.normalizedQuantity(value));
  }

  close(): void {
    if (this.pending) {
      return;
    }

    this.closed.emit();
  }

  imageFor(card: Card): string | null {
    return card.imageUris.normal ?? card.cardFaces?.[0]?.imageUris.normal ?? null;
  }

  sourceLabel(card: Card): string | null {
    if (this.kind !== 'token') {
      return null;
    }

    const source = this.deckTokens().find((entry) => entry.token.scryfallId === card.scryfallId)
      ?.sourceCard.name;

    return source ?? null;
  }

  modalTitle(): string {
    return this.kind === 'token'
      ? 'game.contextMenu.labels.createToken'
      : this.kind === 'emblem'
        ? 'game.contextMenu.labels.addEmblem'
        : 'game.contextMenu.labels.addDungeon';
  }

  searchPlaceholder(): string {
    return 'shared.text.search';
  }

  resultsLabel(): TranslationLabel {
    const count = this.displayCards().length;
    if (this.kind === 'token') {
      return this.showingDeckTokens()
        ? { key: 'shared.text.countCards', params: { count: this.deckTokenCards().length } }
        : { key: 'shared.text.countCards', params: { count } };
    }

    return { key: 'shared.text.countCards', params: { count } };
  }

  emptyStateLabel(): string {
    return this.isTheRingSearch()
      ? 'game.tokenSearchModal.theRingFromGameMechanics'
      : 'game.specialHelpers.modal.noResults';
  }

  addButtonLabel(_card: Card): string {
    return this.kind === 'token'
      ? 'game.contextMenu.labels.createToken'
      : this.kind === 'emblem'
        ? 'game.contextMenu.labels.addEmblem'
        : 'game.contextMenu.labels.addDungeon';
  }

  private async loadDeckTokens(): Promise<void> {
    const deckId = this.deckId;
    if (!deckId) {
      this.loadedDeckId = null;
      this.deckTokens.set([]);
      return;
    }
    if (this.loadedDeckId === deckId && this.deckTokens().length > 0) {
      return;
    }

    this.loadingDeck.set(true);
    this.error.set(null);
    try {
      const response = await firstValueFrom(this.decksApi.tokens(deckId));
      if (!this.open || this.deckId !== deckId) {
        return;
      }

      this.loadedDeckId = deckId;
      this.deckTokens.set(response.data);
    } catch {
      if (this.open && this.deckId === deckId) {
        this.deckTokens.set([]);
        this.error.set('errors.runtime.no-se-pudieron-cargar-los-tokens-del-mazo');
      }
    } finally {
      if (this.open && this.deckId === deckId) {
        this.loadingDeck.set(false);
      }
    }
  }

  private async searchTokens(query: string, version: number): Promise<void> {
    try {
      const response = await firstValueFrom(
        this.cardsApi.search(query, 1, CARD_SEARCH_LIMIT, { tokenOnly: true }),
      );
      if (version !== this.searchVersion || query !== this.query().trim()) {
        return;
      }

      this.searchResults.set(
        filterDistinctCardsByQuery(response.data, query).filter((card) => !isTheRingCard(card)),
      );
      this.error.set(null);
    } catch {
      if (version === this.searchVersion) {
        this.searchResults.set([]);
        this.error.set('errors.runtime.no-se-pudo-buscar-tokens');
      }
    } finally {
      if (version === this.searchVersion) {
        this.searching.set(false);
      }
    }
  }

  private async searchGameplayCards(
    query: string,
    version: number,
    kind: 'emblem' | 'dungeon',
  ): Promise<void> {
    try {
      const response = await firstValueFrom(
        this.cardsApi.search(query, 1, CARD_SEARCH_LIMIT, { gameplayKind: kind }),
      );
      if (this.isStaleGameplaySearch(version, query, kind)) {
        return;
      }

      this.searchResults.set(filterDistinctCardsByQuery(response.data, query));
      this.error.set(null);
    } catch {
      if (version === this.searchVersion) {
        this.searchResults.set([]);
        this.error.set(`Could not load ${kind}s.`);
      }
    } finally {
      if (version === this.searchVersion) {
        this.searching.set(false);
      }
    }
  }

  private isStaleGameplaySearch(
    version: number,
    query: string,
    kind: 'emblem' | 'dungeon',
  ): boolean {
    const currentQuery = this.query().trim();
    const queryMatches = query === '' ? currentQuery.length === 0 : query === currentQuery;

    return version !== this.searchVersion || !queryMatches || this.kind !== kind;
  }

  private resetSearch(): void {
    this.searchVersion++;
    this.query.set('');
    this.searchResults.set([]);
    this.searching.set(false);
    this.error.set(null);
    this.quantity.set(MIN_TOKEN_QUANTITY);
    this.clearSearchTimeout();
  }

  private clearSearchTimeout(): void {
    if (this.searchTimeout === null) {
      return;
    }

    clearTimeout(this.searchTimeout);
    this.searchTimeout = null;
  }

  private normalizedQuantity(value: string | number): number {
    const parsed = typeof value === 'number' ? value : Number.parseInt(value, 10);
    if (!Number.isFinite(parsed)) {
      return MIN_TOKEN_QUANTITY;
    }

    return Math.max(MIN_TOKEN_QUANTITY, Math.min(MAX_TOKEN_QUANTITY, parsed));
  }
}

function normalizeSearchQuery(query: string): string {
  return query.trim().replace(/\s+/g, ' ').toLowerCase();
}
