import { DatePipe, NgTemplateOutlet } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import { ChangeDetectionStrategy, Component, computed, DestroyRef, inject, input, OnChanges, output, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { LucideAngularModule } from 'lucide-angular';
import { firstValueFrom, Observable } from 'rxjs';
import { DeckVersionsApi } from '../../../../core/api/deck-versions.api';
import { RuntimeTranslatePipe } from '../../../../core/localization/runtime-translate.pipe';
import { DeckVersion, DeckVersionChange, DeckVersionDetail, DeckVersionsResponse } from '../../../../core/models/deck-version.model';
import { Deck, DeckSection } from '../../../../core/models/deck.model';
import { CzButtonDirective } from '../../../../shared/ui/button/button.directive';
import { AppModalComponent } from '../../../../shared/ui/app-modal/app-modal.component';
import { PaginationComponent } from '../../../../shared/ui/pagination/pagination.component';
import { DeckVersionsCache } from '../../data-access/deck-versions-cache.service';
import { getRestorableChangeIds, restoreChangePreview } from './deck-version-changes';

type VersionAction =
  | { kind: 'activate'; version: DeckVersion }
  | { kind: 'delete'; version: DeckVersion }
  | { kind: 'restore'; version: DeckVersion; changeId: string };

@Component({
  selector: 'app-deck-versions',
  imports: [DatePipe, NgTemplateOutlet, FormsModule, RuntimeTranslatePipe, CzButtonDirective, AppModalComponent, PaginationComponent, LucideAngularModule],
  templateUrl: './deck-versions.component.html',
  styleUrl: './deck-versions.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckVersionsComponent implements OnChanges {
  readonly deck = input.required<Deck>();
  readonly deckId = computed(() => this.deck().id);
  readonly visibility = computed(() => this.deck().visibility);
  readonly changeLabels: Record<DeckVersionChange['kind'], string> = {
    edit: 'deckVersions.kinds.edit',
    import: 'deckVersions.kinds.import',
    restore: 'deckVersions.kinds.restore',
  };
  readonly sectionLabels: Readonly<Record<string, string>> = {
    commander: 'shared.text.commander',
    main: 'deckBuilder.cards.cardSearch.addToDeck.sectionMain',
    sideboard: 'shared.text.sideboard',
    maybeboard: 'shared.text.considering',
  } satisfies Record<DeckSection, string>;
  readonly deckChanged = output<void>();
  private readonly api = inject(DeckVersionsApi);
  private readonly cache = inject(DeckVersionsCache);
  private readonly destroyRef = inject(DestroyRef);
  private request = 0;
  readonly versions = signal<DeckVersionsResponse | null>(null);
  readonly selectedId = signal<string | null>(null);
  readonly detail = signal<DeckVersionDetail | null>(null);
  private readonly changesPage = signal(1);
  private readonly changesPerPage = 5;
  readonly totalChangePages = computed(() => Math.max(1, Math.ceil((this.detail()?.changes.length ?? 0) / this.changesPerPage)));
  readonly currentChangePage = computed(() => Math.min(this.changesPage(), this.totalChangePages()));
  readonly visibleChanges = computed(() => {
    const start = (this.currentChangePage() - 1) * this.changesPerPage;
    return this.detail()?.changes.slice(start, start + this.changesPerPage) ?? [];
  });
  readonly busy = signal(false);
  readonly error = signal<string | null>(null);
  readonly editing = signal<'create' | 'rename' | null>(null);
  readonly name = signal('');
  readonly pending = signal<VersionAction | null>(null);
  readonly pendingTitle = computed(() => {
    switch (this.pending()?.kind) {
      case 'activate': return 'deckVersions.activateTitle';
      case 'delete': return 'deckVersions.deleteTitle';
      case 'restore': return 'deckVersions.kinds.restore';
      default: return '';
    }
  });
  readonly pendingMessage = computed(() => {
    switch (this.pending()?.kind) {
      case 'activate': return 'deckVersions.confirmActivate';
      case 'delete': return 'deckVersions.confirmDelete';
      case 'restore': return 'deckVersions.confirmRestore';
      default: return '';
    }
  });
  readonly restorePreview = computed(() => {
    const action = this.pending();
    return action?.kind === 'restore' ? restoreChangePreview(this.detail()?.changes ?? [], action.changeId) : [];
  });
  readonly restorableChangeIds = computed(() => getRestorableChangeIds(this.detail()?.changes ?? []));
  readonly versionNameMaxLength = 36;
  readonly dateFormat = 'mediumDate';
  readonly timeFormat = 'HH:mm:ss';
  readonly canSaveName = computed(() => {
    const length = this.name().trim().length;
    return length > 0 && length <= this.versionNameMaxLength;
  });

  constructor() {
    this.destroyRef.onDestroy(() => this.request++);
  }

  ngOnChanges(): void {
    void this.load();
  }

  async load(): Promise<void> {
    const request = ++this.request;
    this.busy.set(true);
    this.error.set(null);
    try {
      const result = await firstValueFrom(this.cache.list(this.deck()));
      if (request !== this.request) return;
      this.versions.set(result);
      if (this.deck().activeVersionId !== result.activeVersionId) {
        this.deckChanged.emit();
      }
      const selected = result.versions.some((v) => v.id === this.selectedId())
        ? this.selectedId()!
        : result.activeVersionId;
      await this.loadDetail(selected, request);
    } catch (error) {
      if (request === this.request) this.showError(error);
    } finally {
      if (request === this.request) this.busy.set(false);
    }
  }

  reload(): Promise<void> {
    this.cache.invalidate();
    return this.load();
  }

  async select(versionId: string): Promise<void> {
    if (this.busy()) return;
    this.editing.set(null);
    this.pending.set(null);
    const request = ++this.request;
    this.busy.set(true);
    this.error.set(null);
    try {
      await this.loadDetail(versionId, request);
    } catch (error) {
      if (request === this.request) this.showError(error);
    } finally {
      if (request === this.request) this.busy.set(false);
    }
  }

  private async loadDetail(versionId: string, request: number, deck = this.deck()): Promise<void> {
    this.selectedId.set(versionId);
    this.changesPage.set(1);
    this.detail.set(null);
    const result = await firstValueFrom(this.cache.detail(deck, versionId));
    if (request === this.request) this.detail.set(result);
  }

  previousChangesPage(): void {
    this.changesPage.set(Math.max(1, this.currentChangePage() - 1));
  }

  nextChangesPage(): void {
    this.changesPage.set(Math.min(this.totalChangePages(), this.currentChangePage() + 1));
  }

  startCreate(): void {
    this.pending.set(null);
    this.error.set(null);
    this.name.set('');
    this.editing.set('create');
  }

  startRename(version: DeckVersion): void {
    this.pending.set(null);
    this.error.set(null);
    this.name.set(version.name);
    this.editing.set('rename');
  }

  cancel(): void {
    if (this.busy()) return;
    this.editing.set(null);
    this.pending.set(null);
    this.error.set(null);
  }

  requestRestore(version: DeckVersion, changeId: string): void {
    if (this.busy() || !this.restorableChangeIds().has(changeId)) return;
    this.editing.set(null);
    this.pending.set({ kind: 'restore', version, changeId });
  }

  async saveName(): Promise<void> {
    const name = this.name().trim();
    const selected = this.selectedId();
    const mode = this.editing();
    const version = this.detail()?.version;
    if (!this.canSaveName() || !selected || !version || !mode || this.busy()) return;
    const previous = new Set(this.versions()?.versions.map((v) => v.id));
    const operation = mode === 'create'
      ? this.api.create(this.deckId(), name, selected, version.revision)
      : this.api.rename(this.deckId(), selected, name);
    await this.run(operation, false, (result) => mode === 'create'
      ? result.versions.find((v) => !previous.has(v.id))?.id ?? selected
      : selected);
  }

  async confirm(): Promise<void> {
    const action = this.pending();
    const state = this.versions();
    if (!action || !state || this.busy()) return;
    const id = this.deckId();
    let operation: Observable<DeckVersionsResponse>;
    if (action.kind === 'activate') {
      operation = this.api.activate(id, action.version.id, state.activeVersionId, action.version.revision);
    } else if (action.kind === 'delete') {
      operation = this.api.remove(id, action.version.id, action.version.revision);
    } else {
      operation = this.api.restore(id, action.version.id, action.changeId, action.version.revision);
    }
    const changed = action.kind === 'activate' || (action.kind === 'restore' && action.version.id === state.activeVersionId);
    await this.run(operation, changed, (result) => action.kind === 'delete' ? result.activeVersionId : action.version.id);
  }

  private async run(
    operation: Observable<DeckVersionsResponse>,
    changed: boolean,
    selection: (result: DeckVersionsResponse) => string,
  ): Promise<void> {
    const request = ++this.request;
    this.busy.set(true);
    this.error.set(null);
    try {
      const result = await firstValueFrom(operation);
      if (request !== this.request) {
        this.cache.invalidate();
        return;
      }
      const activeVersion = result.versions.find((version) => version.id === result.activeVersionId);
      const cacheDeck = {
        ...this.deck(),
        activeVersionId: result.activeVersionId,
        activeVersionRevision: activeVersion?.revision ?? this.deck().activeVersionRevision,
      };
      this.cache.replaceList(cacheDeck, result);
      this.versions.set(result);
      this.editing.set(null);
      this.pending.set(null);
      if (changed) this.deckChanged.emit();
      await this.loadDetail(selection(result), request, cacheDeck);
    } catch (error) {
      if (request !== this.request) return;
      if (error instanceof HttpErrorResponse && error.status === 409) {
        this.pending.set(null);
        this.editing.set(null);
        await this.reload();
      }
      this.showError(error);
    } finally {
      if (request === this.request) this.busy.set(false);
    }
  }

  private showError(error: unknown): void {
    this.error.set(error instanceof HttpErrorResponse && error.status === 409 ? 'deckVersions.conflict'
      : error instanceof HttpErrorResponse && error.status === 422 ? 'deckVersions.nameTaken'
      : 'deckVersions.failed');
  }
}
