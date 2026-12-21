import { HttpErrorResponse } from '@angular/common/http';
import { Injectable, NgZone, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { DeckFoldersApi } from '../../../core/api/deck-folders.api';
import { ContentSafetyService } from '../../../core/content-safety/content-safety.service';
import { DeckFormatsApi } from '../../../core/api/deck-formats.api';
import { DecksApi, OwnedDeckSummary } from '../../../core/api/decks.api';
import { LoadingStore } from '../../../core/loading/loading.store';
import { ApiError } from '../../../core/models/api-responses.model';
import { Card } from '../../../core/models/card.model';
import { Deck, DeckFolder, DeckFolderVisibility, DeckFormat, DeckVisibility } from '../../../core/models/deck.model';
import { bestCardArtImage, bestCardImage } from '../../../shared/utils/card-image';
import { commanderColorIdentityUnion, primaryCommander, secondaryCommander } from '../../../shared/utils/deck-commander';
import { DeckFolderSection } from '../models/deck-list.models';
import { deckEditorIdentifier } from '../utils/deck-route';
import { DEFAULT_PLAYMAT_NAME } from '../../../core/assets/playmat-assets';

const DEFAULT_DECK_BACKGROUND_NAME = DEFAULT_PLAYMAT_NAME;
const DEFAULT_DECK_SLEEVES_NAME = 'facedown_card';

export type DeckListColorFilter = 'all' | 'W' | 'U' | 'B' | 'R' | 'G' | 'C';
export type DeckListBracketFilter = 'all' | '1' | '2' | '3' | '4' | '5';
export type DeckListSortMode = 'name-asc' | 'name-desc';

export interface DeckColorFilterOption {
  value: DeckListColorFilter;
  labelKey: string;
}

export interface DeckManaColorStat {
  readonly color: 'W' | 'U' | 'B' | 'R' | 'G' | 'C';
  readonly percentage: number;
}

const DECK_MANA_COLOR_ORDER: readonly DeckManaColorStat['color'][] = ['W', 'U', 'B', 'R', 'G', 'C'];

@Injectable()
export class DeckListStore {
  readonly maxDeckNameLength = 20;
  readonly maxFolderNameLength = 20;
  readonly maxDeckSearchLength = 20;
  readonly colorFilterOptions: readonly DeckColorFilterOption[] = [
    { value: 'all', labelKey: 'shared.text.any' },
    { value: 'W', labelKey: 'shared.text.white' },
    { value: 'U', labelKey: 'shared.text.blue' },
    { value: 'B', labelKey: 'shared.text.black' },
    { value: 'R', labelKey: 'shared.text.red' },
    { value: 'G', labelKey: 'shared.text.green' },
    { value: 'C', labelKey: 'shared.text.colorless' },
  ];

  private readonly decksApi = inject(DecksApi);
  private readonly contentSafety = inject(ContentSafetyService);
  private readonly deckFoldersApi = inject(DeckFoldersApi);
  private readonly deckFormatsApi = inject(DeckFormatsApi);
  private readonly router = inject(Router);
  private readonly zone = inject(NgZone);
  private readonly loadingStore = inject(LoadingStore);

  readonly decks = signal<Deck[]>([]);
  readonly nextCursor = signal<string | null>(null);
  readonly loadingMore = signal(false);
  readonly summary = signal<OwnedDeckSummary | null>(null);
  private pageRevision = 0;
  readonly folders = signal<DeckFolder[]>([]);
  readonly formats = signal<DeckFormat[]>([]);
  readonly loading = signal(false);
  readonly showListLoading = computed(() => this.loading() && !this.loadingStore.blocking());
  readonly error = signal<string | null>(null);
  readonly createModalOpen = signal(false);
  readonly duplicateSource = signal<Deck | null>(null);
  readonly duplicateMode = computed(() => this.duplicateSource() !== null);
  readonly duplicateDeckMessageParams = computed(() => ({ name: this.duplicateSource()?.name ?? '' }));
  readonly duplicateNameTaken = signal(false);
  readonly folderCreateModalOpen = signal(false);
  readonly folderRenameModalOpen = signal(false);
  readonly folderDeleteModalOpen = signal(false);
  readonly folderUpdating = signal(false);
  readonly deckEditModalOpen = signal(false);
  readonly deleteModalOpen = signal(false);
  readonly deleteTarget = signal<Deck | null>(null);
  readonly deleteBlockedMessage = signal<string | null>(null);
  readonly createSuccessModalOpen = signal(false);
  readonly createSuccessDeck = signal<Deck | null>(null);
  readonly createSuccessPrimaryLabel = signal('deckBuilder.deckList.openDeck');
  readonly deckEditTarget = signal<Deck | null>(null);
  readonly folderTarget = signal<DeckFolder | null>(null);
  readonly createdDeck = signal<Deck | null>(null);
  readonly createdMissing = signal<string[]>([]);
  readonly createdImportMessage = signal<string | null>(null);
  readonly createSubmitting = signal(false);
  readonly createError = signal<string | null>(null);
  readonly createdDeckFileLoading = signal(false);
  readonly createFormLocked = signal(false);
  readonly selectedCommanders = signal<Card[]>([]);
  readonly newDeckBackgroundName = signal(DEFAULT_DECK_BACKGROUND_NAME);
  readonly newDeckSleevesName = signal(DEFAULT_DECK_SLEEVES_NAME);
  private readonly editDeckVisuals = signal({
    backgroundName: DEFAULT_DECK_BACKGROUND_NAME,
    sleevesName: DEFAULT_DECK_SLEEVES_NAME,
  });
  readonly currentFolderId = signal<string | null>(null);
  readonly editingDeckId = signal<string | null>(null);
  readonly searchQuery = signal('');
  readonly colorFilter = signal<DeckListColorFilter>('all');
  readonly bracketFilter = signal<DeckListBracketFilter>('all');
  readonly sortMode = signal<DeckListSortMode>('name-asc');
  readonly folderSections = computed<DeckFolderSection[]>(() => {
    const sections: DeckFolderSection[] = this.folders().map((folder) => ({
      id: folder.id,
      name: folder.name,
      decks: this.decks().filter((deck) => deck.folderId === folder.id),
      isUnfiled: false,
    }));

    sections.push({
      id: null,
      name: 'No folder',
      decks: this.decks().filter((deck) => deck.folderId === null),
      isUnfiled: true,
    });

    return sections;
  });
  readonly currentFolder = computed(() => this.folders().find((folder) => folder.id === this.currentFolderId()) ?? null);
  readonly currentFolderSection = computed<DeckFolderSection>(() => (
    this.folderSections().find((section) => section.id === this.currentFolderId())
    ?? { id: this.currentFolderId(), name: 'Unknown folder', decks: [], isUnfiled: false }
  ));
  readonly unfiledSection = computed<DeckFolderSection>(() => (
    this.folderSections().find((section) => section.isUnfiled)
    ?? { id: null, name: 'No folder', decks: [], isUnfiled: true }
  ));
  readonly selectedFormat = computed(() => this.formats().find((format) => format.id === this.newDeckFormatId) ?? null);
  readonly hasDeckListContent = computed(() => this.decks().length > 0 || this.folders().length > 0);
  readonly totalDeckCount = computed(() => this.summary()?.total ?? this.decks().length);
  readonly publicDeckCount = computed(() => this.summary()?.public ?? this.decks().filter((deck) => deck.visibility === 'public').length);
  readonly privateDeckCount = computed(() => this.summary()?.private ?? this.decks().filter((deck) => (deck.visibility ?? 'private') === 'private').length);
  readonly manaColorStats = computed<readonly DeckManaColorStat[]>(() => this.summary()?.manaColorStats ?? this.buildManaColorStats());
  readonly visibleFolders = computed(() => this.filteredFolders());
  readonly visibleUnfiledDecks = computed(() => this.filterAndSortDecks(this.unfiledSection().decks));
  readonly hasVisibleRootDecks = computed(() => this.visibleUnfiledDecks().length > 0);
  readonly hasVisibleRootFolders = computed(() => this.visibleFolders().length > 0);
  readonly shouldShowRootSectionToggles = computed(() => this.hasVisibleRootDecks() && this.hasVisibleRootFolders());
  readonly visibleCurrentFolderDecks = computed(() => this.filterAndSortDecks(this.currentFolderSection().decks));
  readonly visibleActiveDecks = computed(() => (
    this.currentFolder() ? this.visibleCurrentFolderDecks() : this.visibleUnfiledDecks()
  ));
  readonly hasVisibleRootContent = computed(() => this.hasVisibleRootDecks() || this.hasVisibleRootFolders());
  readonly hasVisibleActiveDecks = computed(() => this.visibleActiveDecks().length > 0);
  readonly folderDeleteMessage = computed(() => {
    const folder = this.folderTarget();
    return folder && this.folderDeckCount(folder.id) > 0 ? 'deckBuilder.deckList.deleteFolderKeepsDecks' : '';
  });
  readonly deleteModalTitle = computed(() => {
    if (this.deleteBlockedMessage()) {
      return 'Deck in use';
    }

    const deck = this.deleteTarget();

    return deck ? `Delete ${deck.name}?` : 'Delete deck';
  });
  readonly deleteModalMessage = computed(() => {
    const blockedMessage = this.deleteBlockedMessage();
    if (blockedMessage) {
      return blockedMessage;
    }

    return '';
  });
  readonly deleteModalPrimaryLabel = computed(() => this.deleteBlockedMessage() ? 'OK' : 'Delete');
  readonly deleteModalShowsSecondary = computed(() => this.deleteBlockedMessage() === null);
  readonly deleteModalIsDanger = computed(() => this.deleteBlockedMessage() === null);
  readonly createSuccessMessage = computed(() => 'deckBuilder.deckList.createSuccessMessage');

  newDeckName = '';
  newDeckFormatId = 'commander';
  newDeckFolderId = '';
  newDeckVisibility: DeckVisibility = 'public';
  newDeckCreateEmpty = false;
  newFolderName = '';
  newFolderVisibility: DeckVisibility = 'private';
  renameFolderName = '';
  renameFolderVisibility: DeckFolderVisibility = 'private';
  renameDeckName = '';
  editDeckName = '';
  editDeckVisibility: DeckVisibility = 'private';
  editDeckFolderId = '';
  get editDeckBackgroundName(): string {
    return this.editDeckVisuals().backgroundName;
  }

  set editDeckBackgroundName(backgroundName: string) {
    this.editDeckVisuals.update((visuals) => ({ ...visuals, backgroundName }));
  }

  get editDeckSleevesName(): string {
    return this.editDeckVisuals().sleevesName;
  }

  set editDeckSleevesName(sleevesName: string) {
    this.editDeckVisuals.update((visuals) => ({ ...visuals, sleevesName }));
  }
  commanderQuery = '';
  createdDecklist = '';
  private createSuccessRedirectUrl: string | null = null;

  constructor() {
    void this.reloadAll();
  }

  async reloadAll(): Promise<void> {
    const revision = ++this.pageRevision;
    this.loadingMore.set(false);
    this.loading.set(true);
    this.error.set(null);

    try {
      const [decksResponse, foldersResponse, formatsResponse, summary]  = await Promise.all([
        firstValueFrom(this.decksApi.list(this.currentFolderId(), false, this.pageOptions())),
        firstValueFrom(this.deckFoldersApi.list()),
        firstValueFrom(this.deckFormatsApi.list()),
        firstValueFrom(this.decksApi.summary()),
      ]);
      if (revision !== this.pageRevision) return;
      this.decks.set(decksResponse.data);
      this.nextCursor.set(decksResponse.nextCursor ?? null);
      this.summary.set(summary);
      this.folders.set(foldersResponse.data);
      this.formats.set(formatsResponse.data);
      if (!this.formats().some((format) => format.id === this.newDeckFormatId) && this.formats().length > 0) {
        this.newDeckFormatId = this.formats()[0].id;
      }
    } catch {
      if (revision === this.pageRevision) this.error.set('errors.runtime.could-not-load-decks');
    } finally {
      if (revision === this.pageRevision) this.loading.set(false);
    }
  }

  private pageOptions() {
    return { q: this.searchQuery().trim(), color: this.colorFilter(), bracket: this.bracketFilter(), sort: this.sortMode() };
  }

  async loadPage(append = false): Promise<void> {
    if (append && (!this.nextCursor() || this.loadingMore())) return;
    const revision = append ? this.pageRevision : ++this.pageRevision;
    const options = append
      ? { ...this.pageOptions(), cursor: this.nextCursor()! }
      : this.pageOptions();
    if (!append) {
      this.nextCursor.set(null);
      this.loading.set(false);
    }
    this.loadingMore.set(true);
    this.error.set(null);
    try {
      const page = await firstValueFrom(this.decksApi.list(this.currentFolderId(), false, options));
      if (revision !== this.pageRevision) return;
      const data = append ? [...this.decks(), ...page.data] : page.data;
      this.decks.set([...new Map(data.map(deck => [deck.id, deck])).values()]);
      this.nextCursor.set(page.nextCursor ?? null);
    } catch {
      if (revision === this.pageRevision) this.error.set('errors.runtime.could-not-load-decks');
    } finally {
      if (revision === this.pageRevision) this.loadingMore.set(false);
    }
  }

  openCreateModal(): void {
    this.duplicateSource.set(null);
    this.duplicateNameTaken.set(false);
    this.newDeckFolderId = this.currentFolderId() ?? '';
    this.createModalOpen.set(true);
  }

  openDuplicateDeckModal(deck: Deck, copySuffix: string): void {
    this.closeCreateModal();
    this.duplicateSource.set(deck);
    this.newDeckName = this.suggestDuplicateDeckName(deck.name, copySuffix);
    this.newDeckFormatId = deck.format;
    this.newDeckFolderId = deck.folderId ?? '';
    this.newDeckVisibility = deck.visibility ?? 'private';
    this.newDeckCreateEmpty = true;
    this.newDeckBackgroundName.set(deck.backgroundName ?? DEFAULT_DECK_BACKGROUND_NAME);
    this.newDeckSleevesName.set(deck.sleevesName ?? DEFAULT_DECK_SLEEVES_NAME);
    this.createModalOpen.set(true);
  }

  closeCreateModal(): void {
    this.newDeckName = '';
    this.newDeckFormatId = this.formats()[0]?.id ?? 'commander';
    this.newDeckFolderId = '';
    this.newDeckVisibility = 'public';
    this.newDeckCreateEmpty = false;
    this.newDeckBackgroundName.set(DEFAULT_DECK_BACKGROUND_NAME);
    this.newDeckSleevesName.set(DEFAULT_DECK_SLEEVES_NAME);
    this.commanderQuery = '';
    this.createdDecklist = '';
    this.createdDeck.set(null);
    this.createdMissing.set([]);
    this.createdImportMessage.set(null);
    this.createSubmitting.set(false);
    this.createError.set(null);
    this.createdDeckFileLoading.set(false);
    this.createFormLocked.set(false);
    this.selectedCommanders.set([]);
    this.duplicateSource.set(null);
    this.duplicateNameTaken.set(false);
    this.createModalOpen.set(false);
  }

  closeCreateFlow(): void {
    const deck = this.createdDeck();
    this.closeCreateModal();
    if (deck) {
      this.createSuccessDeck.set(deck);
      this.createSuccessModalOpen.set(true);
    }
  }

  closeCreateSuccessModal(): void {
    this.createSuccessModalOpen.set(false);
    this.createSuccessDeck.set(null);
  }

  async returnToDeckListFromSuccess(): Promise<void> {
    this.closeCreateSuccessModal();
    await this.reloadAll();
  }

  openCreatedDeckFromSuccess(): void {
    const deck = this.createSuccessDeck();
    const redirectUrl = this.createSuccessRedirectUrl;
    this.closeCreateSuccessModal();
    if (redirectUrl) {
      void this.router.navigateByUrl(redirectUrl);
      return;
    }

    if (deck) {
      void this.router.navigate(['/decks', deckEditorIdentifier(deck)]);
    }
  }

  configureCreateSuccessRedirect(redirectUrl: string | null): void {
    this.createSuccessRedirectUrl = redirectUrl;
    this.createSuccessPrimaryLabel.set(redirectUrl ? 'deckBuilder.deckList.continueToRooms' : 'deckBuilder.deckList.openDeck');
  }

  async cancelCreateFlow(): Promise<void> {
    const deck = this.createdDeck();
    if (!deck) {
      this.closeCreateModal();
      return;
    }

    try {
      await firstValueFrom(this.decksApi.delete(deck.id));
      this.decks.set(this.decks().filter((candidate) => candidate.id !== deck.id));
      void this.reloadAll();
    } catch (error) {
      this.error.set(this.apiErrorMessage(error, 'Could not delete the created deck.'));
    } finally {
      this.closeCreateModal();
    }
  }

  submitCreateModal(): void {
    if (this.createFormLocked()) {
      this.closeCreateFlow();
      return;
    }

    if (this.createSubmitting() || this.duplicateNameTaken()) {
      return;
    }

    void this.create();
  }

  createPrimaryLabel(): string {
    if (this.createFormLocked()) {
      return 'Accept';
    }

    if (this.duplicateMode()) {
      return this.createSubmitting() ? 'deckBuilder.deckList.duplicatingDeck' : 'deckBuilder.deckList.duplicateDeck';
    }

    return this.createSubmitting() ? 'Creating...' : 'Create deck';
  }

  createModalTitle(): string {
    if (this.createFormLocked()) {
      return 'Warning';
    }

    return this.duplicateMode() ? 'deckBuilder.deckList.duplicateDeck' : 'Create deck';
  }

  clearDuplicateNameTaken(): void {
    this.duplicateNameTaken.set(false);
  }

  isCreateFormDisabled(): boolean {
    return this.createSubmitting() || this.createdDeckFileLoading() || this.createFormLocked();
  }

  isCreatePrimaryDisabled(): boolean {
    return this.createSubmitting()
      || this.duplicateNameTaken()
      || this.createdDeckFileLoading()
      || (!this.createFormLocked() && !this.isCreateFormReady());
  }

  isNewDeckNameTooLong(): boolean {
    return this.newDeckName.trim().length > this.maxDeckNameLength;
  }

  newDeckNameHelp(): string {
    return this.nameLengthHelp(this.newDeckName, this.maxDeckNameLength);
  }

  isEditDeckNameTooLong(): boolean {
    return this.editDeckName.trim().length > this.maxDeckNameLength;
  }

  editDeckNameHelp(): string {
    return this.nameLengthHelp(this.editDeckName, this.maxDeckNameLength);
  }

  isNewFolderNameTooLong(): boolean {
    return this.newFolderName.trim().length > this.maxFolderNameLength;
  }

  newFolderNameHelp(): string {
    return this.nameLengthHelp(this.newFolderName, this.maxFolderNameLength);
  }

  isRenameFolderNameTooLong(): boolean {
    return this.renameFolderName.trim().length > this.maxFolderNameLength;
  }

  renameFolderNameHelp(): string {
    return this.nameLengthHelp(this.renameFolderName, this.maxFolderNameLength);
  }

  canSaveFolderRename(): boolean {
    const folder = this.folderTarget();
    const name = this.renameFolderName.trim();
    if (!folder || name === '' || name.length > this.maxFolderNameLength) {
      return false;
    }

    return name !== folder.name.trim()
      || this.renameFolderVisibility !== (folder.visibility ?? 'private');
  }

  hasCreateImportError(): boolean {
    return this.createFormLocked() && this.createdMissing().length === 0 && this.createdImportMessage() !== null;
  }

  onFormatChange(): void {
    if (!this.selectedFormat()?.hasCommander) {
      this.commanderQuery = '';
      this.selectedCommanders.set([]);
    }
  }

  loadCreatedDeckFile(event: Event): void {
    const input = event.target as HTMLInputElement;
    if (!input.files?.[0]) {
      return;
    }

    this.createdDeckFileLoading.set(true);
    this.readDecklistFile(
      event,
      (content) => {
        this.createdDecklist = content;
      },
      () => {
        this.createdDeckFileLoading.set(false);
      },
      () => {
        this.error.set('errors.runtime.could-not-load-deck-file');
      },
    );
  }

  setNewDeckCreateEmpty(createEmpty: boolean): void {
    this.newDeckCreateEmpty = createEmpty;
    if (!createEmpty) {
      return;
    }

    this.commanderQuery = '';
    this.createdDecklist = '';
    this.selectedCommanders.set([]);
  }

  setCommanderQuery(query: string): void {
    this.commanderQuery = query;
  }

  selectCommander(card: Card): void {
    if (this.selectedCommanders().some((selected) => selected.scryfallId === card.scryfallId)) {
      this.commanderQuery = '';
      return;
    }
    if (this.selectedCommanders().length >= 2) {
      return;
    }

    this.selectedCommanders.set([...this.selectedCommanders(), card]);
    this.commanderQuery = '';
  }

  removeCommander(scryfallId: string): void {
    this.selectedCommanders.set(this.selectedCommanders().filter((card) => card.scryfallId !== scryfallId));
  }

  selectedCommanderImage(card: Card): string | null {
    return bestCardImage(card);
  }

  setSearchQuery(query: string): void {
    this.searchQuery.set(query.slice(0, this.maxDeckSearchLength));
    void this.loadPage();
  }

  setColorFilter(filter: DeckListColorFilter): void {
    this.colorFilter.set(filter);
    void this.loadPage();
  }

  setBracketFilter(filter: DeckListBracketFilter): void {
    this.bracketFilter.set(filter);
    void this.loadPage();
  }

  setSortMode(sortMode: DeckListSortMode): void {
    this.sortMode.set(sortMode);
    void this.loadPage();
  }

  hasSelectedCommanderSlots(): boolean {
    return this.selectedCommanders().length > 0;
  }

  canSelectAnotherCommander(): boolean {
    return this.selectedCommanders().length < 2;
  }

  openFolderCreateModal(): void {
    this.newFolderName = '';
    this.newFolderVisibility = 'private';
    this.folderCreateModalOpen.set(true);
  }

  closeFolderCreateModal(): void {
    this.newFolderName = '';
    this.newFolderVisibility = 'private';
    this.folderCreateModalOpen.set(false);
  }

  async createFolder(): Promise<void> {
    const name = this.newFolderName.trim();
    if (!name || name.length > this.maxFolderNameLength) {
      return;
    }

    if (this.contentSafety.hasProhibitedContent(name)) {
      this.contentSafety.showProhibitedContentModal();
      return;
    }

    try {
      const response = await firstValueFrom(this.deckFoldersApi.create(name, this.newFolderVisibility));
      this.folders.set([response.folder, ...this.folders()]);
      this.closeFolderCreateModal();
    } catch {
      this.error.set('errors.runtime.could-not-create-folder');
    }
  }

  openRenameFolderModal(folder: DeckFolder): void {
    this.folderTarget.set(folder);
    this.renameFolderName = folder.name;
    this.renameFolderVisibility = folder.visibility ?? 'private';
    this.folderRenameModalOpen.set(true);
  }

  closeFolderRenameModal(): void {
    this.folderRenameModalOpen.set(false);
    this.folderTarget.set(null);
    this.renameFolderName = '';
    this.renameFolderVisibility = 'private';
  }

  async renameFolder(): Promise<void> {
    const folder = this.folderTarget();
    const name = this.renameFolderName.trim();
    if (!folder || !this.canSaveFolderRename()) {
      return;
    }

    if (this.contentSafety.hasProhibitedContent(name)) {
      this.contentSafety.showProhibitedContentModal();
      return;
    }

    try {
      const response = await firstValueFrom(this.deckFoldersApi.rename(folder.id, name, this.renameFolderVisibility));
      this.folders.set(this.folders().map((candidate) => candidate.id === folder.id ? response.folder : candidate));
      this.closeFolderRenameModal();
    } catch {
      this.error.set('errors.runtime.could-not-rename-folder');
    }
  }

  async updateFolderName(folder: DeckFolder, name: string): Promise<void> {
    const trimmedName = name.trim();
    if (!trimmedName || trimmedName.length > this.maxFolderNameLength || trimmedName === folder.name) {
      return;
    }
    if (this.contentSafety.hasProhibitedContent(trimmedName)) {
      this.contentSafety.showProhibitedContentModal();
      return;
    }
    await this.updateFolderMetadata(folder, trimmedName, folder.visibility ?? 'private');
  }

  async toggleFolderVisibility(folder: DeckFolder): Promise<void> {
    const visibility = (folder.visibility ?? 'private') === 'private' ? 'public' : 'private';
    await this.updateFolderMetadata(folder, folder.name, visibility);
  }

  private async updateFolderMetadata(folder: DeckFolder, name: string, visibility: DeckFolderVisibility): Promise<void> {
    if (this.folderUpdating()) {
      return;
    }
    this.folderUpdating.set(true);
    try {
      const response = await firstValueFrom(this.deckFoldersApi.rename(folder.id, name, visibility));
      this.folders.update((folders) => folders.map((candidate) => candidate.id === folder.id ? response.folder : candidate));
    } catch {
      this.error.set('errors.runtime.could-not-rename-folder');
    } finally {
      this.folderUpdating.set(false);
    }
  }

  deleteFolder(folder: DeckFolder): void {
    this.folderTarget.set(folder);
    this.folderDeleteModalOpen.set(true);
  }

  async confirmDeleteFolder(): Promise<void> {
    const folder = this.folderTarget();
    if (!folder) {
      return;
    }

    try {
      await firstValueFrom(this.deckFoldersApi.delete(folder.id));
      this.folders.set(this.folders().filter((candidate) => candidate.id !== folder.id));
      this.decks.set(this.decks().map((deck) => deck.folderId === folder.id ? { ...deck, folderId: null } : deck));
      void this.reloadAll();
      if (this.currentFolderId() === folder.id) {
        this.currentFolderId.set(null);
    void this.loadPage();
      }
      if (this.newDeckFolderId === folder.id) {
        this.newDeckFolderId = '';
      }
      this.folderDeleteModalOpen.set(false);
      this.folderTarget.set(null);
    } catch {
      this.error.set('errors.runtime.could-not-delete-folder');
    }
  }

  async create(): Promise<void> {
    const name = this.newDeckName.trim();
    const duplicateSource = this.duplicateSource();
    const commanderScryfallIds = this.newDeckCreateEmpty
      ? []
      : this.selectedCommanders().map((card) => card.scryfallId);
    if (!this.isCreateFormReady()) {
      return;
    }

    if (this.contentSafety.hasProhibitedContent(name)) {
      this.contentSafety.showProhibitedContentModal();
      return;
    }

    this.createSubmitting.set(true);
    this.createError.set(null);
    this.createdMissing.set([]);
    this.createdImportMessage.set(null);
    this.createFormLocked.set(false);

    const showCreationLoading = !duplicateSource;
    if (showCreationLoading) {
      this.createModalOpen.set(false);
      this.loadingStore.startBlocking();
    }

    try {
      const response = duplicateSource
        ? await firstValueFrom(this.decksApi.duplicate(duplicateSource.id, {
          name,
          folderId: this.newDeckFolderId || null,
          visibility: this.newDeckVisibility,
          backgroundName: this.newDeckBackgroundName(),
          sleevesName: this.newDeckSleevesName(),
        }))
        : await firstValueFrom(this.decksApi.create(
          name,
          this.newDeckFolderId || null,
          this.newDeckVisibility,
          this.newDeckFormatId,
          {
            backgroundName: this.newDeckBackgroundName(),
            sleevesName: this.newDeckSleevesName(),
          },
        ));
      const deck = response.deck;
      this.createdDeck.set(deck);
      this.createdMissing.set([]);
      this.createdImportMessage.set(null);
      this.decks.set([deck, ...this.decks()]);

      if (this.newDeckCreateEmpty) {
        this.closeCreateModal();
        await this.reloadAll();
        await this.router.navigate(['/decks', deckEditorIdentifier(deck)]);
        return;
      }

      const imported = await this.importCreatedDeck(commanderScryfallIds);
      await this.reloadAll();
      if (!imported) {
        if (showCreationLoading) this.createModalOpen.set(true);
        return;
      }
      if (this.createdMissing().length > 0) {
        this.createFormLocked.set(true);
        if (showCreationLoading) this.createModalOpen.set(true);
        return;
      }

      this.closeCreateFlow();
    } catch (error) {
      if (duplicateSource && this.apiErrorCode(error) === 'deck.name_taken') {
        this.duplicateNameTaken.set(true);
      } else if (showCreationLoading) {
        this.createError.set(this.apiErrorMessage(error, 'Could not create deck.'));
      } else {
        this.error.set(this.apiErrorMessage(error, duplicateSource ? 'Could not duplicate deck.' : 'Could not create deck.'));
      }
      if (showCreationLoading) this.createModalOpen.set(true);
    } finally {
      this.createSubmitting.set(false);
      if (showCreationLoading) this.loadingStore.stopBlocking();
    }
  }

  async importCreatedDeck(commanderScryfallIds: string[] = []): Promise<boolean> {
    const deck = this.createdDeck();
    if (!deck || !this.createdDecklist.trim()) {
      return true;
    }

    try {
      const response = await firstValueFrom(this.decksApi.importDecklist(
        deck.id,
        this.createdDecklist,
        commanderScryfallIds.length > 0 ? { commanderScryfallIds } : {},
      ));
      const importedCards = response.summary?.importedCards
        ?? (response.deck.cards ?? []).reduce((total, entry) => total + entry.quantity, 0);
      const parsedCards = response.summary?.parsedCards ?? 0;
      this.createdDeck.set(response.deck);
      this.createdMissing.set(response.missing);
      this.createdImportMessage.set(`${parsedCards} parsed cards, ${importedCards} imported, ${response.missing.length} missing.`);
      this.decks.set(this.decks().map((candidate) => candidate.id === response.deck.id ? response.deck : candidate));
      return true;
    } catch (error) {
      this.createdImportMessage.set(this.apiErrorMessage(error, 'Could not import deck.'));
      this.createFormLocked.set(true);
      return false;
    }
  }

  deleteDeck(deck: Deck): void {
    this.deleteTarget.set(deck);
    this.deleteBlockedMessage.set(null);
    this.deleteModalOpen.set(true);
  }

  closeDeleteModal(): void {
    this.deleteModalOpen.set(false);
    this.deleteTarget.set(null);
    this.deleteBlockedMessage.set(null);
  }

  enterFolder(folderId: string): void {
    this.currentFolderId.set(folderId);
    void this.loadPage();
  }

  leaveFolder(): void {
    this.currentFolderId.set(null);
    void this.loadPage();
  }

  openDeck(deck: Deck): void {
    void this.router.navigate(['/decks', deckEditorIdentifier(deck)]);
  }

  deckHasIssues(deck: Deck): boolean {
    return deck.valid === false;
  }

  deckIssueTooltip(deck: Deck): string {
    return deck.valid === false ? 'Deck is not valid for its current format.' : '';
  }

  folderDeckCount(folderId: string): number {
    return this.summary()?.folders.find(folder => folder.folderId === folderId)?.count ?? this.decks().filter((deck) => deck.folderId === folderId).length;
  }

  deckCommanderImage(deck: Deck): string | null {
    return bestCardArtImage(primaryCommander(deck));
  }

  deckCommanderBackground(deck: Deck): string | null {
    const imageUrl = this.deckCommanderImage(deck);
    return imageUrl ? `url("${imageUrl}")` : null;
  }

  deckSecondaryCommanderImage(deck: Deck): string | null {
    return bestCardArtImage(secondaryCommander(deck));
  }

  deckSecondaryCommanderBackground(deck: Deck): string | null {
    const imageUrl = this.deckSecondaryCommanderImage(deck);
    return imageUrl ? `url("${imageUrl}")` : null;
  }

  hasDualCommanderArt(deck: Deck): boolean {
    return this.deckCommanderImage(deck) !== null && this.deckSecondaryCommanderImage(deck) !== null;
  }

  commanderColorIdentity(deck: Deck): string[] | null {
    if (!primaryCommander(deck)) {
      return null;
    }

    const colors = commanderColorIdentityUnion(deck);

    return colors.length > 0 ? colors : ['1'];
  }

  shouldWarnNewDeckPublicInPrivateFolder(): boolean {
    return this.newDeckVisibility === 'public' && this.folderIsPrivate(this.newDeckFolderId);
  }

  shouldWarnEditDeckPublicInPrivateFolder(): boolean {
    return this.editDeckVisibility === 'public' && this.folderIsPrivate(this.editDeckFolderId);
  }

  canSaveDeckEdit(): boolean {
    const deck = this.deckEditTarget();
    const name = this.editDeckName.trim();
    if (!deck || name === '' || name.length > this.maxDeckNameLength) {
      return false;
    }

    return name !== deck.name.trim()
      || this.editDeckVisibility !== (deck.visibility ?? 'private')
      || (this.editDeckFolderId || null) !== (deck.folderId ?? null)
      || this.editDeckBackgroundName !== (deck.backgroundName ?? DEFAULT_DECK_BACKGROUND_NAME)
      || this.editDeckSleevesName !== (deck.sleevesName ?? DEFAULT_DECK_SLEEVES_NAME);
  }

  openDeckEditModal(deck: Deck): void {
    this.deckEditTarget.set(deck);
    this.editDeckName = deck.name;
    this.editDeckVisibility = deck.visibility ?? 'private';
    this.editDeckFolderId = deck.folderId ?? '';
    this.editDeckVisuals.set({
      backgroundName: deck.backgroundName ?? DEFAULT_DECK_BACKGROUND_NAME,
      sleevesName: deck.sleevesName ?? DEFAULT_DECK_SLEEVES_NAME,
    });
    this.deckEditModalOpen.set(true);
  }

  closeDeckEditModal(): void {
    this.deckEditModalOpen.set(false);
    this.deckEditTarget.set(null);
    this.editDeckName = '';
    this.editDeckVisibility = 'private';
    this.editDeckFolderId = '';
    this.editDeckVisuals.set({
      backgroundName: DEFAULT_DECK_BACKGROUND_NAME,
      sleevesName: DEFAULT_DECK_SLEEVES_NAME,
    });
  }

  cancelDeckRename(): void {
    this.editingDeckId.set(null);
    this.renameDeckName = '';
  }

  async saveDeckRename(deck: Deck): Promise<void> {
    if (this.editingDeckId() !== deck.id) {
      return;
    }

    const name = this.renameDeckName.trim();
    if (!name || name === deck.name) {
      this.cancelDeckRename();
      return;
    }

    if (this.contentSafety.hasProhibitedContent(name)) {
      this.contentSafety.showProhibitedContentModal();
      return;
    }

    try {
      const response = await firstValueFrom(this.decksApi.rename(deck.id, name));
      this.decks.set(this.decks().map((candidate) => candidate.id === deck.id ? response.deck : candidate));
      void this.reloadAll();
    } catch (error) {
      this.error.set(this.apiErrorMessage(error, 'Could not rename deck.'));
    } finally {
      this.cancelDeckRename();
    }
  }

  async saveDeckEdit(): Promise<void> {
    const deck = this.deckEditTarget();
    const name = this.editDeckName.trim();
    if (!deck || !this.canSaveDeckEdit()) {
      return;
    }

    if (this.contentSafety.hasProhibitedContent(name)) {
      this.contentSafety.showProhibitedContentModal();
      return;
    }

    try {
      const payload = {
        name,
        visibility: this.editDeckVisibility,
        folderId: this.editDeckFolderId || null,
        ...(this.editDeckBackgroundName !== (deck.backgroundName ?? DEFAULT_DECK_BACKGROUND_NAME)
          ? { backgroundName: this.editDeckBackgroundName }
          : {}),
        ...(this.editDeckSleevesName !== (deck.sleevesName ?? DEFAULT_DECK_SLEEVES_NAME)
          ? { sleevesName: this.editDeckSleevesName }
          : {}),
      };
      const response = await firstValueFrom(this.decksApi.update(deck.id, payload));
      this.decks.set(this.decks().map((candidate) => candidate.id === deck.id ? response.deck : candidate));
      void this.reloadAll();
      this.closeDeckEditModal();
    } catch (error) {
      this.error.set(this.apiErrorMessage(error, 'Could not update deck.'));
    }
  }

  async confirmDeleteDeck(): Promise<void> {
    if (this.deleteBlockedMessage()) {
      this.closeDeleteModal();
      return;
    }

    const deck = this.deleteTarget();
    if (!deck) {
      return;
    }

    try {
      await firstValueFrom(this.decksApi.delete(deck.id));
      this.decks.set(this.decks().filter((candidate) => candidate.id !== deck.id));
      void this.reloadAll();
      this.closeDeleteModal();
    } catch (error) {
      if (this.apiErrorCode(error) === 'deck.in_use') {
        this.deleteBlockedMessage.set(this.apiErrorMessage(error, 'This deck cannot be deleted because it is being used in a game.'));
        return;
      }

      this.error.set(this.apiErrorMessage(error, 'Could not delete deck.'));
    }
  }

  private apiErrorMessage(error: unknown, fallback: string): string {
    const response = this.apiError(error);
    if (response && response.error.trim()) {
      return response.error;
    }

    return fallback;
  }

  private apiErrorCode(error: unknown): string | null {
    return this.apiError(error)?.code ?? null;
  }

  private apiError(error: unknown): ApiError | null {
    if (!(error instanceof HttpErrorResponse) || !error.error || typeof error.error !== 'object') {
      return null;
    }

    const response = error.error as Partial<ApiError>;
    if (typeof response.error !== 'string') {
      return null;
    }

    return typeof response.code === 'string'
      ? { error: response.error, code: response.code }
      : { error: response.error };
  }

  private isCreateFormReady(): boolean {
    const deckName = this.newDeckName.trim();

    return deckName !== ''
      && deckName.length <= this.maxDeckNameLength
      && this.newDeckFormatId.trim() !== ''
      && (this.newDeckCreateEmpty || this.createdDecklist.trim() !== '');
  }

  private nameLengthHelp(name: string, maxLength: number): string {
    return `${name.trim().length}/${maxLength} characters`;
  }

  private suggestDuplicateDeckName(sourceName: string, copySuffix: string): string {
    const existingNames = new Set(this.decks().map((deck) => deck.name.trim().toLocaleLowerCase()));
    const suffix = Array.from(copySuffix.trim() || 'copy').slice(0, 10).join('');

    for (let copyNumber = 1; ; ++copyNumber) {
      const number = copyNumber === 1 ? '' : ` ${copyNumber}`;
      const tail = ` (${suffix}${number})`;
      const availableSourceLength = Math.max(0, this.maxDeckNameLength - tail.length);
      let sourcePrefix = '';
      for (const character of sourceName) {
        if (sourcePrefix.length + character.length > availableSourceLength) {
          break;
        }
        sourcePrefix += character;
      }
      const candidate = `${sourcePrefix.trimEnd()}${tail}`;

      if (!existingNames.has(candidate.toLocaleLowerCase())) {
        return candidate;
      }
    }
  }

  private folderIsPrivate(folderId: string | null): boolean {
    if (!folderId) {
      return false;
    }

    return this.folders().some((folder) => folder.id === folderId && (folder.visibility ?? 'private') === 'private');
  }

  private filteredFolders(): DeckFolder[] {
    if (this.colorFilter() !== 'all' || this.bracketFilter() !== 'all') {
      return [];
    }

    const normalizedSearch = this.normalizedSearch();

    return [...this.folders()]
      .filter((folder) => normalizedSearch === '' || folder.name.toLocaleLowerCase().includes(normalizedSearch))
      .sort((firstFolder, secondFolder) => this.compareByName(firstFolder.name, secondFolder.name));
  }

  private filterAndSortDecks(decks: Deck[]): Deck[] {
    return decks
      .filter((deck) => this.matchesDeckSearch(deck) && this.matchesDeckColor(deck))
      .sort((firstDeck, secondDeck) => this.compareByName(firstDeck.name, secondDeck.name));
  }

  private matchesDeckSearch(deck: Deck): boolean {
    const normalizedSearch = this.normalizedSearch();
    if (normalizedSearch === '') {
      return true;
    }

    return deck.name.toLocaleLowerCase().includes(normalizedSearch);
  }

  private matchesDeckColor(deck: Deck): boolean {
    const colorFilter = this.colorFilter();
    if (colorFilter === 'all') {
      return true;
    }

    const colors = this.commanderColorIdentity(deck) ?? [];

    return colorFilter === 'C'
      ? colors.length === 0 || colors.includes('C')
      : colors.includes(colorFilter);
  }

  private compareByName(firstName: string, secondName: string): number {
    const direction = this.sortMode() === 'name-desc' ? -1 : 1;

    return firstName.localeCompare(secondName, undefined, { sensitivity: 'base' }) * direction;
  }

  private buildManaColorStats(): readonly DeckManaColorStat[] {
    const deckColorIdentities = this.decks()
      .map((deck) => this.commanderColorIdentity(deck)?.filter((color) => this.isManaColor(color)) ?? null)
      .filter((colors): colors is DeckManaColorStat['color'][] => colors !== null && colors.length > 0);

    if (deckColorIdentities.length <= 1) {
      return [];
    }

    const counts = new Map<DeckManaColorStat['color'], number>(DECK_MANA_COLOR_ORDER.map((color) => [color, 0]));
    let totalSymbols = 0;

    for (const colors of deckColorIdentities) {
      for (const color of colors) {
        counts.set(color, (counts.get(color) ?? 0) + 1);
        totalSymbols += 1;
      }
    }

    if (totalSymbols === 0) {
      return [];
    }

    return DECK_MANA_COLOR_ORDER
      .map((color) => ({
        color,
        percentage: Math.round(((counts.get(color) ?? 0) / totalSymbols) * 100),
      }));
  }

  private isManaColor(value: string): value is DeckManaColorStat['color'] {
    return DECK_MANA_COLOR_ORDER.includes(value as DeckManaColorStat['color']);
  }

  private normalizedSearch(): string {
    return this.searchQuery().trim().toLocaleLowerCase();
  }

  private readDecklistFile(
    event: Event,
    onLoaded: (content: string) => void,
    onSettled: () => void = () => {},
    onError: () => void = () => {},
  ): void {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) {
      return;
    }

    const reader = new FileReader();
    reader.onload = () => {
      this.zone.run(() => {
        onLoaded(String(reader.result ?? ''));
        input.value = '';
        onSettled();
      });
    };
    reader.onerror = () => {
      this.zone.run(() => {
        input.value = '';
        onError();
        onSettled();
      });
    };
    try {
      reader.readAsText(file);
    } catch {
      this.zone.run(() => {
        input.value = '';
        onError();
        onSettled();
      });
    }
  }
}
