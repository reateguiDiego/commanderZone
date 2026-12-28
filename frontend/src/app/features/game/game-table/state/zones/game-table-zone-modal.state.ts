import { Injectable, signal } from '@angular/core';
import { GameCardInstance, GameZoneName } from '../../../../../core/models/game.model';

export interface ZoneModalState {
  playerId: string;
  zone: GameZoneName;
  title: string;
  selectedCardId: string | null;
  cards: GameCardInstance[];
  filterSourceCards: readonly GameCardInstance[] | null;
  total: number;
  type: string;
  search: string;
  showFilters: boolean;
  readOnly: boolean;
  allowRandomSelect: boolean;
  allowGiveDestination?: boolean;
  allowReorder: boolean;
  drawOrderLabels: readonly string[];
  viewTopCount: number | null;
  /** The viewer is authorized to use the cards' current library order. */
  libraryImageOrderAuthorized?: boolean;
  selectedCard: GameCardInstance | null;
  loading: boolean;
}

@Injectable()
export class GameTableZoneModalState {
  readonly zoneModal = signal<ZoneModalState | null>(null);
  private session = 0;

  currentSession(): number {
    return this.session;
  }

  isCurrentSession(session: number): boolean {
    return this.session === session && this.zoneModal() !== null;
  }

  open(
    playerId: string,
    zone: GameZoneName,
    title: string,
    selectedCardId: string | null = null,
    readOnly = false,
    options: { allowGiveDestination?: boolean } = {},
  ): void {
    this.session++;
    this.zoneModal.set({
      playerId,
      zone,
      title,
      selectedCardId,
      cards: [],
      filterSourceCards: null,
      total: 0,
      type: '',
      search: '',
      showFilters: true,
      readOnly,
      allowRandomSelect: true,
      allowGiveDestination: options.allowGiveDestination === true,
      allowReorder: false,
      drawOrderLabels: [],
      viewTopCount: null,
      libraryImageOrderAuthorized: false,
      selectedCard: null,
      loading: true,
    });
  }

  openFixed(
    playerId: string,
    zone: GameZoneName,
    title: string,
    cards: GameCardInstance[],
    selectedCardId: string | null = null,
    allowRandomSelect = false,
    options: { readOnly?: boolean; allowGiveDestination?: boolean; allowReorder?: boolean; drawOrderLabels?: readonly string[]; viewTopCount?: number | null; showFilters?: boolean; libraryImageOrderAuthorized?: boolean } = {},
  ): void {
    this.session++;
    this.zoneModal.set({
      playerId,
      zone,
      title,
      selectedCardId,
      cards,
      filterSourceCards: options.showFilters === true ? cards : null,
      total: cards.length,
      type: '',
      search: '',
      showFilters: options.showFilters === true,
      readOnly: options.readOnly === true,
      allowRandomSelect,
      allowGiveDestination: options.allowGiveDestination === true,
      allowReorder: options.allowReorder === true,
      drawOrderLabels: options.drawOrderLabels ?? [],
      viewTopCount: options.viewTopCount ?? null,
      libraryImageOrderAuthorized: options.libraryImageOrderAuthorized === true,
      selectedCard: cards.find((card) => card.instanceId === selectedCardId) ?? cards[0] ?? null,
      loading: false,
    });
  }

  setLoading(): void {
    const modal = this.zoneModal();
    if (!modal) {
      return;
    }

    this.zoneModal.set({ ...modal, loading: true });
  }

  setLoaded(cards: GameCardInstance[], total: number, filterSourceCards?: readonly GameCardInstance[] | null): void {
    const modal = this.zoneModal();
    if (!modal) {
      return;
    }

    this.zoneModal.set({
      ...modal,
      cards,
      filterSourceCards: filterSourceCards === undefined ? modal.filterSourceCards : filterSourceCards,
      total,
      selectedCard: cards.find((card) => card.instanceId === modal.selectedCardId) ?? cards[0] ?? null,
      drawOrderLabels: modal.drawOrderLabels.slice(0, cards.length),
      loading: false,
    });
  }

  patchFilters(patch: Partial<Pick<ZoneModalState, 'type' | 'search'>>): void {
    const modal = this.zoneModal();
    if (!modal) {
      return;
    }

    this.zoneModal.set({ ...modal, ...patch });
  }

  selectCard(card: GameCardInstance): void {
    const modal = this.zoneModal();
    if (!modal) {
      return;
    }

    this.zoneModal.set({ ...modal, selectedCardId: card.instanceId, selectedCard: card });
  }

  replaceCards(cards: GameCardInstance[]): void {
    const modal = this.zoneModal();
    if (!modal) {
      return;
    }

    const fixedSlotCount = modal.allowReorder
      ? Math.max(modal.total, modal.drawOrderLabels.length, cards.length)
      : cards.length;

    this.zoneModal.set({
      ...modal,
      cards,
      filterSourceCards: null,
      total: fixedSlotCount,
      selectedCard: cards.find((card) => card.instanceId === modal.selectedCardId) ?? cards[0] ?? null,
      drawOrderLabels: modal.allowReorder ? modal.drawOrderLabels : modal.drawOrderLabels.slice(0, cards.length),
    });
  }

  removeCards(instanceIds: readonly string[]): void {
    const modal = this.zoneModal();
    if (!modal || instanceIds.length === 0) {
      return;
    }

    const movedIds = new Set(instanceIds);
    const cards = modal.cards.filter((card) => !movedIds.has(card.instanceId));
    const removedCount = modal.cards.length - cards.length;
    if (removedCount === 0) {
      return;
    }

    const fixedSlotCount = modal.allowReorder
      ? Math.max(modal.total, modal.drawOrderLabels.length)
      : Math.max(0, modal.total - removedCount);

    this.zoneModal.set({
      ...modal,
      cards,
      filterSourceCards: null,
      total: fixedSlotCount,
      selectedCard: cards.find((card) => card.instanceId === modal.selectedCardId) ?? cards[0] ?? null,
      drawOrderLabels: modal.allowReorder ? modal.drawOrderLabels : modal.drawOrderLabels.slice(0, cards.length),
      loading: false,
    });
  }

  close(): void {
    this.session++;
    this.zoneModal.set(null);
  }
}

