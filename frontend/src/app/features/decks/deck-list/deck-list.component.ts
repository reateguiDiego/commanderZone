import { RuntimeTranslatePipe } from '../../../core/localization/runtime-translate.pipe';
import { TranslationService } from '../../../core/localization/translation.service';
import { ChangeDetectionStrategy, Component, HostListener, OnDestroy, OnInit, computed, inject, signal } from '@angular/core';
import { ActivatedRoute } from '@angular/router';
import { FormsModule } from '@angular/forms';
import { LucideAngularModule } from 'lucide-angular';
import { type Deck, type DeckFolder } from '../../../core/models/deck.model';
import { AppThemeAssetsService } from '../../../core/theme/app-theme-assets.service';
import { CardAutocompleteComponent } from '../../../shared/components/card-autocomplete/card-autocomplete.component';
import { DeckVisibilityPillComponent } from '../../../shared/components/deck-visibility-pill/deck-visibility-pill.component';
import { VisibilityChoiceComponent } from '../../../shared/components/visibility-choice/visibility-choice.component';
import { FormatSelectComponent, type FormatSelectOption } from '../../../shared/components/format-select/format-select.component';
import { AppModalComponent } from '../../../shared/ui/app-modal/app-modal.component';
import { PrettyScrollDirective } from '../../../shared/ui/pretty-scroll/pretty-scroll.directive';
import { ManaSymbolsComponent } from '../../../shared/mana/mana-symbols/mana-symbols.component';
import { Card } from '../../../core/models/card.model';
import { type DeckListColorFilter, type DeckListSortMode, DeckListStore } from '../data-access/deck-list.store';
import { DeckListCardComponent } from './components/deck-list-card/deck-list-card.component';
import { CzButtonDirective } from '../../../shared/ui/button/button.directive';
import { CompactCheckboxComponent } from '../../../shared/ui/compact-checkbox/compact-checkbox.component';
import { HeroRuleComponent } from '../../../shared/ui/hero-rule/hero-rule.component';
import { GlobalLoaderComponent } from '../../../shared/ui/global-loader/global-loader.component';
import { BackButtonComponent } from '../../../shared/ui/back-button/back-button.component';
import { TooltipComponent } from '../../../shared/ui/tooltip/tooltip.component';
import { DeviceProfileService } from '../../../shared/services/device-profile.service';
import {
  DEFAULT_PLAYMAT_PATH,
  playmatNameFromPath,
  playmatPathFromName,
} from './components/create-playmat-spoiler/create-playmat-spoiler.component';
import {
  DEFAULT_SLEEVE_PATH,
  sleeveNameFromPath,
  sleevePathFromName,
} from './components/create-sleeve-spoiler/create-sleeve-spoiler.component';
import { DeckCosmeticSelectionComponent } from '../components/deck-cosmetic-selection/deck-cosmetic-selection.component';

interface CommanderHoverPreview {
  imageUrl: string;
  x: number;
  y: number;
}

type CosmeticEditor = 'playmat' | 'sleeve' | null;
type CosmeticEditorContext = 'create' | 'edit' | null;
type RootListSection = 'decks' | 'folders';

@Component({
  selector: 'app-deck-list',
  imports: [
    RuntimeTranslatePipe,
    FormsModule,
    LucideAngularModule,
    AppModalComponent,
    CardAutocompleteComponent,
    DeckVisibilityPillComponent,
    PrettyScrollDirective,
    VisibilityChoiceComponent,
    FormatSelectComponent,
    ManaSymbolsComponent,
    DeckListCardComponent,
    CzButtonDirective,
    CompactCheckboxComponent,
    GlobalLoaderComponent,
    HeroRuleComponent,
    BackButtonComponent,
    TooltipComponent,
    DeckCosmeticSelectionComponent,
  ],
  templateUrl: './deck-list.component.html',
  styleUrl: './deck-list.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [DeckListStore],
})
export class DeckListComponent implements OnInit, OnDestroy {
  readonly store = inject(DeckListStore);
  readonly themeAssets = inject(AppThemeAssetsService);
  readonly deviceProfile = inject(DeviceProfileService);
  private readonly translations = inject(TranslationService);
  private readonly route = inject(ActivatedRoute);
  readonly maxSelectedCommanders = 2;
  readonly commanderHoverPreview = signal<CommanderHoverPreview | null>(null);
  readonly activeFolderActionsId = signal<string | null>(null);
  readonly collapsedRootSections = signal<ReadonlySet<RootListSection>>(new Set<RootListSection>());
  readonly activeCosmeticEditor = signal<CosmeticEditor>(null);
  readonly cosmeticEditorContext = signal<CosmeticEditorContext>(null);
  readonly createPlaymatEditorOpen = computed(() => this.isCosmeticEditorOpen('create', 'playmat'));
  readonly createSleeveEditorOpen = computed(() => this.isCosmeticEditorOpen('create', 'sleeve'));
  readonly editPlaymatEditorOpen = computed(() => this.isCosmeticEditorOpen('edit', 'playmat'));
  readonly editSleeveEditorOpen = computed(() => this.isCosmeticEditorOpen('edit', 'sleeve'));
  readonly selectedPlaymatPath = computed(() => playmatPathFromName(this.store.newDeckBackgroundName()));
  readonly draftPlaymatPath = signal(DEFAULT_PLAYMAT_PATH);
  readonly selectedSleevePath = computed(() => sleevePathFromName(this.store.newDeckSleevesName()));
  readonly draftSleevePath = signal(DEFAULT_SLEEVE_PATH);
  readonly editSelectedPlaymatPath = computed(() => playmatPathFromName(this.store.editDeckBackgroundName));
  readonly editDraftPlaymatPath = signal(DEFAULT_PLAYMAT_PATH);
  readonly editSelectedSleevePath = computed(() => sleevePathFromName(this.store.editDeckSleevesName));
  readonly editDraftSleevePath = signal(DEFAULT_SLEEVE_PATH);
  readonly searchPanelOpen = signal(false);
  readonly createModalTitle = computed(() => {
    switch (this.createCosmeticEditor()) {
      case 'playmat':
        return 'deckBuilder.deckList.playmat';
      case 'sleeve':
        return 'deckBuilder.deckList.sleeve';
      default:
        return this.store.createModalTitle();
    }
  });
  readonly editModalTitle = computed(() => {
    switch (this.editCosmeticEditor()) {
      case 'playmat':
        return 'deckBuilder.deckList.playmat';
      case 'sleeve':
        return 'deckBuilder.deckList.sleeve';
      default:
        return 'deckBuilder.deckList.editDeck';
    }
  });
  readonly colorFilterOptions = computed<readonly FormatSelectOption[]>(() =>
    this.store.colorFilterOptions.map((option) => ({
      id: option.value,
      labelKey: option.labelKey,
      manaSymbols: option.value === 'all' ? undefined : [option.value],
    })),
  );
  readonly sortModeOptions: readonly FormatSelectOption[] = [
    { id: 'name-asc', labelKey: 'deckBuilder.deckList.sortMode.nameAsc' },
    { id: 'name-desc', labelKey: 'deckBuilder.deckList.sortMode.nameDesc' },
  ];
  readonly folderOptions = computed<readonly FormatSelectOption[]>(() => [
    { id: '', labelKey: 'deckBuilder.deckList.noFolder' },
    ...this.store.folders().map((folder) => ({ id: folder.id, name: folder.name })),
  ]);
  readonly importDecklistDisclaimerKey = computed(() => (
    this.store.selectedCommanders().length === this.maxSelectedCommanders
      ? 'deckBuilder.deckList.ifYouIncludeYourCommandersInThe'
      : 'deckBuilder.deckList.ifYouIncludeYourCommanderInThe'
  ));

  private commanderHoverTimer: ReturnType<typeof setTimeout> | null = null;
  private pendingCommanderPreview: CommanderHoverPreview | null = null;

  ngOnInit(): void {
    this.openRequestedCreateIntent();
  }

  ngOnDestroy(): void {
    this.clearCommanderHoverTimer();
  }

  @HostListener('document:pointerdown', ['$event'])
  onDocumentPointerDown(event: PointerEvent): void {
    const target = event.target;
    if (!(target instanceof Element)) {
      return;
    }

    if (!target.closest('.folder-card-actions')) {
      this.activeFolderActionsId.set(null);
    }

    if (target.closest('.commander-preview-body')) {
      return;
    }

    this.hideCommanderPreview();
  }

  @HostListener('window:scroll')
  closeFolderActionsMenuOnPageScroll(): void {
    if (this.activeFolderActionsId() !== null) {
      this.activeFolderActionsId.set(null);
    }
  }

  createDeckNameCountHint(): string {
    return `${this.store.newDeckName.trim().length}/${this.store.maxDeckNameLength}`;
  }

  openDeckEditModal(deck: Deck): void {
    this.store.openDeckEditModal(deck);
  }

  openDuplicateDeckModal(deck: Deck): void {
    const suffixKey = 'deckBuilder.deckList.duplicateDeckCopySuffix';
    const suffix = this.translations.instant(suffixKey);
    this.store.openDuplicateDeckModal(
      deck,
      typeof suffix === 'string' && suffix !== suffixKey ? suffix : 'copy',
    );
  }

  openPlaymatEditor(context: Exclude<CosmeticEditorContext, null> = 'create'): void {
    if (context === 'edit') {
      this.editDraftPlaymatPath.set(this.editSelectedPlaymatPath());
    } else {
      this.draftPlaymatPath.set(this.selectedPlaymatPath());
    }

    this.cosmeticEditorContext.set(context);
    this.activeCosmeticEditor.set('playmat');
  }

  openSleeveEditor(context: Exclude<CosmeticEditorContext, null> = 'create'): void {
    if (context === 'edit') {
      this.editDraftSleevePath.set(this.editSelectedSleevePath());
    } else {
      this.draftSleevePath.set(this.selectedSleevePath());
    }

    this.cosmeticEditorContext.set(context);
    this.activeCosmeticEditor.set('sleeve');
  }

  closeCosmeticEditor(): void {
    if (this.cosmeticEditorContext() === 'edit') {
      this.editDraftPlaymatPath.set(this.editSelectedPlaymatPath());
      this.editDraftSleevePath.set(this.editSelectedSleevePath());
    } else {
      this.draftPlaymatPath.set(this.selectedPlaymatPath());
      this.draftSleevePath.set(this.selectedSleevePath());
    }

    this.activeCosmeticEditor.set(null);
    this.cosmeticEditorContext.set(null);
  }

  selectDraftPlaymat(path: string): void {
    if (this.cosmeticEditorContext() === 'edit') {
      this.editDraftPlaymatPath.set(path);
      return;
    }

    this.draftPlaymatPath.set(path);
  }

  savePlaymatSelection(): void {
    if (this.cosmeticEditorContext() === 'edit') {
      const selectedPath = this.editDraftPlaymatPath();
      this.store.editDeckBackgroundName = playmatNameFromPath(selectedPath);
    } else {
      this.store.newDeckBackgroundName.set(playmatNameFromPath(this.draftPlaymatPath()));
    }

    this.activeCosmeticEditor.set(null);
    this.cosmeticEditorContext.set(null);
  }

  selectDraftSleeve(path: string): void {
    if (this.cosmeticEditorContext() === 'edit') {
      this.editDraftSleevePath.set(path);
      return;
    }

    this.draftSleevePath.set(path);
  }

  saveSleeveSelection(): void {
    if (this.cosmeticEditorContext() === 'edit') {
      const selectedPath = this.editDraftSleevePath();
      this.store.editDeckSleevesName = sleeveNameFromPath(selectedPath);
    } else {
      this.store.newDeckSleevesName.set(sleeveNameFromPath(this.draftSleevePath()));
    }

    this.activeCosmeticEditor.set(null);
    this.cosmeticEditorContext.set(null);
  }

  setColorFilter(value: string): void {
    if (this.isDeckListColorFilter(value)) {
      this.store.setColorFilter(value);
    }
  }

  setSortMode(value: string): void {
    if (this.isDeckListSortMode(value)) {
      this.store.setSortMode(value);
    }
  }

  setNewDeckFolder(value: string): void {
    this.store.newDeckFolderId = value;
  }

  toggleSearchPanel(searchInput: HTMLInputElement): void {
    const shouldOpen = !this.searchPanelOpen();
    this.searchPanelOpen.set(shouldOpen);

    if (shouldOpen) {
      setTimeout(() => searchInput.focus(), 0);
    }
  }

  isRootSectionCollapsed(section: RootListSection): boolean {
    return this.collapsedRootSections().has(section);
  }

  toggleRootSection(section: RootListSection): void {
    this.collapsedRootSections.update((collapsedSections) => {
      const next = new Set(collapsedSections);
      if (next.has(section)) {
        next.delete(section);
      } else {
        next.add(section);
      }

      return next;
    });
  }

  toggleFolderActionsMenu(folderId: string, event: MouseEvent): void {
    event.stopPropagation();
    this.activeFolderActionsId.update((activeFolderId) => activeFolderId === folderId ? null : folderId);
  }

  selectRenameFolder(folder: DeckFolder, event: MouseEvent): void {
    event.stopPropagation();
    this.activeFolderActionsId.set(null);
    this.store.openRenameFolderModal(folder);
  }

  selectDeleteFolder(folder: DeckFolder, event: MouseEvent): void {
    event.stopPropagation();
    this.activeFolderActionsId.set(null);
    this.store.deleteFolder(folder);
  }

  handleFolderActionsKeydown(folderId: string, event: KeyboardEvent): void {
    if (event.key === 'Enter' || event.key === ' ') {
      event.stopPropagation();
    }

    if (event.key === 'Escape' && this.activeFolderActionsId() === folderId) {
      event.preventDefault();
      event.stopPropagation();
      this.activeFolderActionsId.set(null);
      const actionsArea = event.currentTarget;
      if (actionsArea instanceof HTMLElement) {
        actionsArea.querySelector<HTMLButtonElement>('.deck-card-actions-trigger')?.focus();
      }
    }
  }

  closeFolderActionsMenuOnFocusExit(event: FocusEvent): void {
    const actionsArea = event.currentTarget;

    if (actionsArea instanceof HTMLElement && event.relatedTarget instanceof Node && actionsArea.contains(event.relatedTarget)) {
      return;
    }

    this.activeFolderActionsId.set(null);
  }

  scheduleCommanderPreview(event: MouseEvent, imageUrl: string): void {
    this.pendingCommanderPreview = { imageUrl, ...this.previewPosition(event.currentTarget) };
    this.clearCommanderHoverTimer();
    this.commanderHoverTimer = setTimeout(() => {
      if (this.pendingCommanderPreview) {
        this.commanderHoverPreview.set(this.pendingCommanderPreview);
      }
      this.commanderHoverTimer = null;
    }, 260);
  }

  scheduleCommanderCardPreview(event: MouseEvent, commander: Card): void {
    const imageUrl = this.store.selectedCommanderImage(commander);
    if (!imageUrl) {
      return;
    }

    this.scheduleCommanderPreview(event, imageUrl);
  }

  moveCommanderPreview(event: MouseEvent): void {
    const anchorPosition = this.previewPosition(event.currentTarget);
    const current = this.commanderHoverPreview();
    if (current) {
      this.commanderHoverPreview.set({ ...current, ...anchorPosition });
      return;
    }

    if (this.pendingCommanderPreview) {
      this.pendingCommanderPreview = {
        imageUrl: this.pendingCommanderPreview.imageUrl,
        ...anchorPosition,
      };
    }
  }

  hideCommanderPreview(): void {
    this.clearCommanderHoverTimer();
    this.pendingCommanderPreview = null;
    this.commanderHoverPreview.set(null);
  }

  removeCommander(commanderScryfallId: string): void {
    this.hideCommanderPreview();
    this.store.removeCommander(commanderScryfallId);
  }

  submitCreateModal(): void {
    this.hideCommanderPreview();
    this.activeCosmeticEditor.set(null);
    this.store.submitCreateModal();
  }

  async cancelCreateFlow(): Promise<void> {
    this.hideCommanderPreview();
    this.closeCosmeticEditor();
    await this.store.cancelCreateFlow();
  }

  private createCosmeticEditor(): CosmeticEditor {
    return this.cosmeticEditorContext() === 'create' ? this.activeCosmeticEditor() : null;
  }

  private editCosmeticEditor(): CosmeticEditor {
    return this.cosmeticEditorContext() === 'edit' ? this.activeCosmeticEditor() : null;
  }

  private isCosmeticEditorOpen(context: Exclude<CosmeticEditorContext, null>, editor: Exclude<CosmeticEditor, null>): boolean {
    return this.cosmeticEditorContext() === context && this.activeCosmeticEditor() === editor;
  }

  private previewPosition(target: EventTarget | null): { x: number; y: number } {
    const margin = 12;
    const previewWidth = 288;
    const previewHeight = 402;
    const anchor = this.previewAnchorElement(target);
    if (!anchor) {
      return { x: margin, y: margin };
    }

    const rect = anchor.getBoundingClientRect();
    const anchorCenterX = rect.left + (rect.width / 2);
    const anchorCenterY = rect.top + (rect.height / 2);
    let x = anchorCenterX - previewWidth - 24;
    let y = anchorCenterY - (previewHeight / 2);

    if (x < margin) {
      x = anchorCenterX + 24;
    }

    return {
      x: Math.max(margin, Math.min(x, window.innerWidth - previewWidth - margin)),
      y: Math.max(margin, Math.min(y, window.innerHeight - previewHeight - margin)),
    };
  }

  private previewAnchorElement(target: EventTarget | null): HTMLElement | null {
    if (!(target instanceof HTMLElement)) {
      return null;
    }

    if (target.classList.contains('commander-preview-image')) {
      return target;
    }

    return target.querySelector<HTMLElement>('.commander-preview-image');
  }

  private clearCommanderHoverTimer(): void {
    if (this.commanderHoverTimer) {
      clearTimeout(this.commanderHoverTimer);
      this.commanderHoverTimer = null;
    }
  }

  private openRequestedCreateIntent(): void {
    const intent = this.route.snapshot.queryParamMap.get('intent');

    if (intent === 'import' || intent === 'new') {
      this.store.configureCreateSuccessRedirect(this.safeNextPath(this.route.snapshot.queryParamMap.get('next')));
      this.store.openCreateModal();
    }
  }

  private safeNextPath(nextPath: string | null): string | null {
    return nextPath === '/rooms' ? nextPath : null;
  }

  private isDeckListColorFilter(value: string): value is DeckListColorFilter {
    return ['all', 'W', 'U', 'B', 'R', 'G', 'C'].includes(value);
  }

  private isDeckListSortMode(value: string): value is DeckListSortMode {
    return value === 'name-asc' || value === 'name-desc';
  }
}
