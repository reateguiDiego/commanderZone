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
import { type DeckListBracketFilter, type DeckListColorFilter, type DeckListSortMode, DeckListStore } from '../data-access/deck-list.store';
import { DeckListCardComponent } from './components/deck-list-card/deck-list-card.component';
import { CzButtonDirective } from '../../../shared/ui/button/button.directive';
import { BackButtonComponent } from '../../../shared/ui/back-button/back-button.component';
import { DeckHeaderEditControlComponent } from '../../../shared/ui/deck-header-edit-control/deck-header-edit-control.component';
import { DeckHeaderNameEditorComponent } from '../../../shared/ui/deck-header-name-editor/deck-header-name-editor.component';
import { CompactCheckboxComponent } from '../../../shared/ui/compact-checkbox/compact-checkbox.component';
import { HeroRuleComponent } from '../../../shared/ui/hero-rule/hero-rule.component';
import { GlobalLoaderComponent } from '../../../shared/ui/global-loader/global-loader.component';
import { DeckCosmeticsPreviewComponent, type DeckCosmeticSelectionKind } from '../../../shared/ui/deck-cosmetics-preview/deck-cosmetics-preview.component';
import { TooltipComponent } from '../../../shared/ui/tooltip/tooltip.component';
import { DeviceProfileService } from '../../../shared/services/device-profile.service';
import {
  DEFAULT_PLAYMAT_PATH,
  PLAYMAT_OPTIONS,
  playmatNameFromPath,
  playmatPathFromName,
} from './components/create-playmat-spoiler/create-playmat-spoiler.component';
import {
  DEFAULT_SLEEVE_PATH,
  SLEEVE_OPTIONS,
  sleeveNameFromPath,
  sleevePathFromName,
} from './components/create-sleeve-spoiler/create-sleeve-spoiler.component';
import { DeckCosmeticSelectionComponent, isCosmeticSelectionExpanded, type CosmeticTier } from '../components/deck-cosmetic-selection/deck-cosmetic-selection.component';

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
    BackButtonComponent,
    DeckHeaderEditControlComponent,
    DeckHeaderNameEditorComponent,
    CompactCheckboxComponent,
    GlobalLoaderComponent,
    HeroRuleComponent,
    DeckCosmeticsPreviewComponent,
    TooltipComponent,
    DeckCosmeticSelectionComponent,
  ],
  templateUrl: './deck-list.component.html',
  styleUrls: ['./deck-list.component.scss', './deck-list-modals.component.scss'],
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
  readonly cosmeticTier = signal<CosmeticTier>('free');
  readonly cosmeticSelectionExpanded = computed(() => isCosmeticSelectionExpanded(this.activeCosmeticEditor(), this.cosmeticTier()));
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
  readonly selectedPlaymatIsPremium = computed(() => PLAYMAT_OPTIONS.some((option) => option.path === this.selectedPlaymatPath() && option.premium));
  readonly selectedSleeveIsPremium = computed(() => SLEEVE_OPTIONS.some((option) => option.path === this.selectedSleevePath() && option.premium));
  readonly editPlaymatIsPremium = computed(() => PLAYMAT_OPTIONS.some((option) => option.path === this.editSelectedPlaymatPath() && option.premium));
  readonly editSleeveIsPremium = computed(() => SLEEVE_OPTIONS.some((option) => option.path === this.editSelectedSleevePath() && option.premium));
  readonly editDraftSleevePath = signal(DEFAULT_SLEEVE_PATH);
  readonly canSaveCosmeticSelection = computed(() => {
    const editing = this.cosmeticEditorContext() === 'edit';
    switch (this.activeCosmeticEditor()) {
      case 'playmat':
        return editing
          ? this.editDraftPlaymatPath() !== this.editSelectedPlaymatPath()
          : this.draftPlaymatPath() !== this.selectedPlaymatPath();
      case 'sleeve':
        return editing
          ? this.editDraftSleevePath() !== this.editSelectedSleevePath()
          : this.draftSleevePath() !== this.selectedSleevePath();
      default:
        return false;
    }
  });
  readonly filtersExpanded = signal(false);
  readonly activeFilterCount = computed(() =>
    Number(this.store.searchQuery().trim().length > 0)
    + Number(this.store.colorFilter() !== 'all')
    + Number(this.store.bracketFilter() !== 'all')
    + Number(this.store.sortMode() !== 'name-asc'),
  );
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
  readonly bracketFilterOptions: readonly FormatSelectOption[] = [
    { id: 'all', labelKey: 'shared.text.all' },
    ...([1, 2, 3, 4, 5] as const).map((bracket) => ({
      id: String(bracket),
      labelKey: 'bracket.tooltip.current',
      translationParams: { bracket },
    })),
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

  openCosmeticEditor(kind: DeckCosmeticSelectionKind, context: Exclude<CosmeticEditorContext, null>): void {
    if (kind === 'playmat') {
      this.openPlaymatEditor(context);
    } else {
      this.openSleeveEditor(context);
    }
  }

  openPlaymatEditor(context: Exclude<CosmeticEditorContext, null> = 'create'): void {
    this.cosmeticTier.set('free');
    if (context === 'edit') {
      this.editDraftPlaymatPath.set(this.editSelectedPlaymatPath());
    } else {
      this.draftPlaymatPath.set(this.selectedPlaymatPath());
    }

    this.cosmeticEditorContext.set(context);
    this.activeCosmeticEditor.set('playmat');
  }

  openSleeveEditor(context: Exclude<CosmeticEditorContext, null> = 'create'): void {
    this.cosmeticTier.set('free');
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

  setBracketFilter(value: string): void {
    if (this.isDeckListBracketFilter(value)) {
      this.store.setBracketFilter(value);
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
    if (this.createPlaymatEditorOpen() || this.createSleeveEditorOpen()) {
      this.saveActiveCosmeticSelection();
      return;
    }
    this.hideCommanderPreview();
    this.activeCosmeticEditor.set(null);
    this.store.submitCreateModal();
  }

  submitEditModal(): void {
    if (this.editPlaymatEditorOpen() || this.editSleeveEditorOpen()) {
      this.saveActiveCosmeticSelection();
      return;
    }
    void this.store.saveDeckEdit();
  }

  closeEditModal(): void {
    this.closeCosmeticEditor();
    this.store.closeDeckEditModal();
  }

  closeCreateModalFromHeader(): void {
    this.closeCosmeticEditor();
    if (this.store.createdDeck()) {
      this.store.closeCreateFlow();
    } else {
      void this.cancelCreateFlow();
    }
  }

  private saveActiveCosmeticSelection(): void {
    if (!this.canSaveCosmeticSelection()) return;
    if (this.activeCosmeticEditor() === 'playmat') {
      this.savePlaymatSelection();
    } else if (this.activeCosmeticEditor() === 'sleeve') {
      this.saveSleeveSelection();
    }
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

  private isDeckListBracketFilter(value: string): value is DeckListBracketFilter {
    return ['all', '1', '2', '3', '4', '5'].includes(value);
  }

  private isDeckListSortMode(value: string): value is DeckListSortMode {
    return value === 'name-asc' || value === 'name-desc';
  }
}
