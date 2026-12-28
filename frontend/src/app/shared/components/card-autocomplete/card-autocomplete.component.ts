import { RuntimeTranslatePipe } from '../../../core/localization/runtime-translate.pipe';
import { ChangeDetectionStrategy, Component, ElementRef, EventEmitter, HostListener, Input, OnDestroy, Output, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { LucideAngularModule } from 'lucide-angular';
import { firstValueFrom } from 'rxjs';
import { CardsApi, CardSearchFilters } from '../../../core/api/cards.api';
import { Card } from '../../../core/models/card.model';
import { ManaSymbolsComponent } from '../../mana/mana-symbols/mana-symbols.component';
import { PrettyScrollDirective } from '../../ui/pretty-scroll/pretty-scroll.directive';
import { isCommanderCandidate } from '../../utils/commander-candidate';
import { filterDistinctCardsByQuery } from '../../utils/card-search';
import { bestCardArtImage } from '../../utils/card-image';
import { isEmblemCard, isSchemeCard, isTokenCard } from '../../utils/token-card';
import { CzButtonDirective } from '../../ui/button/button.directive';

const AUTOCOMPLETE_SEARCH_LIMIT = 40;
const MAX_CARD_QUANTITY = 99;

export interface CardAutocompleteSelection {
  card: Card;
  quantity: number;
}

@Component({
  selector: 'app-card-autocomplete',
  imports: [
    RuntimeTranslatePipe,
    FormsModule,
    LucideAngularModule,
    ManaSymbolsComponent,
    PrettyScrollDirective,
    CzButtonDirective,
  ],
  templateUrl: './card-autocomplete.component.html',
  styleUrl: './card-autocomplete.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CardAutocompleteComponent implements OnDestroy {
  readonly cardArtImage = bestCardArtImage;
  readonly maxQuantity = MAX_CARD_QUANTITY;
  private readonly cardsApi = inject(CardsApi);
  private readonly hostElement = inject<ElementRef<HTMLElement>>(ElementRef);

  readonly results = signal<Card[]>([]);
  readonly loading = signal(false);
  readonly searched = signal(false);
  readonly quantities = signal<Record<string, number>>({});

  @Input() placeholder = 'Search cards';
  @Input() actionLabel = 'Select';
  @Input() minQueryLength = 2;
  @Input() clearOnSelect = false;
  @Input() showQuantity = false;
  @Input() filters: CardSearchFilters = {};
  @Input() commanderCandidateOnly = false;
  @Input() excludeTokens = false;
  @Input() excludeEmblems = false;
  @Input() excludeSchemes = false;
  @Input() query = '';
  @Input() disabled = false;

  @Output() queryChange = new EventEmitter<string>();
  @Output() cardSelected = new EventEmitter<CardAutocompleteSelection>();

  private searchTimeout: ReturnType<typeof setTimeout> | null = null;
  private searchVersion = 0;
  private lastQuery = '';
  private lastSignature = '';

  ngOnDestroy(): void {
    if (this.searchTimeout) {
      clearTimeout(this.searchTimeout);
    }
  }

  @HostListener('document:pointerdown', ['$event'])
  onDocumentPointerDown(event: PointerEvent): void {
    const target = event.target;
    if (!(target instanceof Node)) {
      return;
    }

    if (this.hostElement.nativeElement.contains(target)) {
      return;
    }

    this.closeOverlay();
  }

  onQueryInput(value: string): void {
    if (this.disabled) {
      return;
    }

    this.query = value;
    this.queryChange.emit(value);

    if (this.searchTimeout) {
      clearTimeout(this.searchTimeout);
    }

    const query = value.trim();
    if (query.length < this.minQueryLength) {
      this.resetResults();
      return;
    }

    this.searched.set(false);
    this.loading.set(true);
    const version = ++this.searchVersion;
    this.searchTimeout = setTimeout(() => {
      void this.search(query, version);
    }, 320);
  }

  quantityFor(cardId: string): number {
    return this.quantities()[cardId] ?? 1;
  }

  setQuantity(cardId: string, value: unknown, input?: HTMLInputElement): void {
    const quantity = this.normalizeQuantity(value);
    if (input && Number(value) > MAX_CARD_QUANTITY) {
      input.value = String(quantity);
    }
    this.quantities.set({
      ...this.quantities(),
      [cardId]: quantity,
    });
  }

  selectCard(card: Card): void {
    if (this.disabled) {
      return;
    }

    const quantity = this.showQuantity ? this.normalizeQuantity(this.quantityFor(card.scryfallId)) : 1;
    this.cardSelected.emit({ card, quantity });
    this.results.set([]);
    this.searched.set(false);
    this.lastQuery = '';
    this.lastSignature = '';
    this.quantities.set({});

    if (this.clearOnSelect) {
      this.query = '';
      this.queryChange.emit('');
      return;
    }

    this.query = card.name;
    this.queryChange.emit(card.name);
  }

  private async search(query: string, version: number): Promise<void> {
    try {
      const response = await firstValueFrom(this.cardsApi.search(query, 1, AUTOCOMPLETE_SEARCH_LIMIT, this.filters));
      if (version !== this.searchVersion || query !== this.query.trim()) {
        return;
      }

      const distinctCards = filterDistinctCardsByQuery(response.data, query);
      const filteredCards = distinctCards.filter((card) => {
        if (this.excludeTokens && isTokenCard(card)) {
          return false;
        }

        if (this.excludeEmblems && isEmblemCard(card)) {
          return false;
        }

        if (this.excludeSchemes && isSchemeCard(card)) {
          return false;
        }

        if (this.commanderCandidateOnly && !isCommanderCandidate(card)) {
          return false;
        }

        return true;
      });
      const signature = filteredCards.map((card) => card.scryfallId).join('|');
      if (signature === this.lastSignature && query === this.lastQuery) {
        return;
      }

      this.lastQuery = query;
      this.lastSignature = signature;
      this.results.set(filteredCards);
    } catch {
      if (version === this.searchVersion) {
        this.results.set([]);
      }
    } finally {
      if (version === this.searchVersion) {
        this.loading.set(false);
        this.searched.set(true);
      }
    }
  }

  private normalizeQuantity(value: unknown): number {
    const numeric = Number.parseInt(String(value ?? 1), 10);
    return Number.isFinite(numeric) && numeric > 0 ? Math.min(numeric, MAX_CARD_QUANTITY) : 1;
  }

  private resetResults(): void {
    this.results.set([]);
    this.loading.set(false);
    this.searched.set(false);
    this.lastQuery = '';
    this.lastSignature = '';
    this.quantities.set({});
  }

  private closeOverlay(): void {
    if (this.searchTimeout) {
      clearTimeout(this.searchTimeout);
      this.searchTimeout = null;
    }

    this.searchVersion += 1;
    this.loading.set(false);
    this.results.set([]);
    this.searched.set(false);
  }
}
