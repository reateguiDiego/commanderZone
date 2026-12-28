import { HttpErrorResponse } from '@angular/common/http';
import { importProvidersFrom, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Check, ChevronLeft, ChevronRight, GitCompareArrows, History, Info, Layers3, LucideAngularModule, Pencil, Plus, RefreshCcw, RotateCcw, Trash2 } from 'lucide-angular';
import { of, throwError } from 'rxjs';
import { DeckVersionsApi } from '../../../../core/api/deck-versions.api';
import { LanguagePreferencesService } from '../../../../core/localization/language-preferences.service';
import { DeckVersion, DeckVersionDetail, DeckVersionsResponse } from '../../../../core/models/deck-version.model';
import { DeckVersionsComponent } from './deck-versions.component';
import { DeckVersionsCache } from '../../data-access/deck-versions-cache.service';

describe('DeckVersionsComponent', () => {
  const active: DeckVersion = {
    id: 'active', name: 'Version 1', revision: 1, changeCount: 1,
    createdAt: '2026-01-01T00:00:00Z', updatedAt: '2026-01-01T00:00:00Z',
  };
  const alternative: DeckVersion = { ...active, id: 'alternative', name: 'Alternative', revision: 0, changeCount: 0 };
  const initial: DeckVersionsResponse = { activeVersionId: active.id, versions: [active] };
  const deck = {
    id: 'deck', name: 'Deck', format: 'commander', folderId: null,
    activeVersionId: active.id, activeVersionRevision: active.revision,
  };

  async function setup() {
    const cardLanguage = signal('en');
    const api = {
      list: vi.fn().mockReturnValue(of(initial)),
      detail: vi.fn((_deck: string, id: string) => of<DeckVersionDetail>({
        version: id === active.id ? active : alternative, changes: [], cardNames: {},
      })),
      create: vi.fn().mockReturnValue(of({ ...initial, versions: [active, alternative] })),
      activate: vi.fn().mockReturnValue(of({ activeVersionId: alternative.id, versions: [active, alternative] })),
      remove: vi.fn(),
      rename: vi.fn(),
      restore: vi.fn(),
    };
    await TestBed.configureTestingModule({
      imports: [DeckVersionsComponent],
      providers: [
        { provide: DeckVersionsApi, useValue: api },
        { provide: LanguagePreferencesService, useValue: { cardLanguage } },
        DeckVersionsCache,
        importProvidersFrom(LucideAngularModule.pick({ Check, ChevronLeft, ChevronRight, GitCompareArrows, History, Info, Layers3, Pencil, Plus, RefreshCcw, RotateCcw, Trash2 })),
      ],
    }).compileComponents();
    const fixture = TestBed.createComponent(DeckVersionsComponent);
    fixture.componentRef.setInput('deck', deck);
    fixture.detectChanges();
    await fixture.componentInstance.load();
    fixture.detectChanges();
    api.list.mockClear();
    return { fixture, component: fixture.componentInstance, api, cardLanguage };
  }

  it('copies the selected version and activates only after confirmation', async () => {
    const { component, api } = await setup();
    component.startCreate();
    component.name.set('Alternative');
    await component.saveName();
    expect(api.create).toHaveBeenCalledWith('deck', 'Alternative', active.id, active.revision);
    expect(component.selectedId()).toBe(alternative.id);
    const changed = vi.fn();
    component.deckChanged.subscribe(changed);
    component.pending.set({ kind: 'activate', version: alternative });
    expect(api.activate).not.toHaveBeenCalled();
    await component.confirm();
    expect(api.activate).toHaveBeenCalledWith('deck', alternative.id, active.id, 0);
    expect(changed).toHaveBeenCalledOnce();
  });

  it('reuses the list and details after leaving and reopening the tab', async () => {
    const { fixture, component, api } = await setup();
    await component.select(alternative.id);
    api.detail.mockClear();
    fixture.destroy();

    const reopened = TestBed.createComponent(DeckVersionsComponent);
    reopened.componentRef.setInput('deck', deck);
    reopened.detectChanges();
    await reopened.componentInstance.load();
    await reopened.componentInstance.select(alternative.id);
    expect(api.list).not.toHaveBeenCalled();
    expect(api.detail).not.toHaveBeenCalled();
    reopened.destroy();
  });

  it('refreshes cached data when the active revision or card language changes', async () => {
    const { fixture, component, api, cardLanguage } = await setup();
    api.detail.mockClear();
    fixture.componentRef.setInput('deck', { ...deck, activeVersionRevision: 2 });
    fixture.detectChanges();
    await component.load();
    expect(api.list).toHaveBeenCalledTimes(1);
    expect(api.detail).toHaveBeenCalledTimes(1);

    cardLanguage.set('es');
    await component.load();
    expect(api.list).toHaveBeenCalledTimes(2);
    expect(api.detail).toHaveBeenCalledTimes(2);
  });

  it('forces a fresh list and detail on manual reload', async () => {
    const { component, api } = await setup();
    api.detail.mockClear();
    await component.reload();
    expect(api.list).toHaveBeenCalledOnce();
    expect(api.detail).toHaveBeenCalledOnce();
  });

  it('keeps the mutation response cached when the active deck refreshes', async () => {
    const { fixture, component, api } = await setup();
    component.pending.set({ kind: 'activate', version: alternative });
    await component.confirm();
    api.detail.mockClear();

    fixture.componentRef.setInput('deck', {
      ...deck, activeVersionId: alternative.id, activeVersionRevision: alternative.revision,
    });
    fixture.detectChanges();
    await component.load();
    expect(api.list).not.toHaveBeenCalled();
    expect(api.detail).not.toHaveBeenCalled();
  });

  it('opens the naming dialog before saving a version', async () => {
    const { fixture, component, api } = await setup();
    component.startCreate();
    fixture.detectChanges();
    const dialog = fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement | null;
    expect(dialog?.querySelector('input[name="versionName"]')).toBeTruthy();
    expect(api.create).not.toHaveBeenCalled();
    component.cancel();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).toBeNull();
  });

  it('only saves names up to 36 characters', async () => {
    const { component, api } = await setup();
    component.startRename({ ...active, name: 'x'.repeat(40) });
    expect(component.canSaveName()).toBe(false);
    await component.saveName();
    expect(api.rename).not.toHaveBeenCalled();
    component.name.set('x'.repeat(36));
    expect(component.canSaveName()).toBe(true);
    component.name.set('x'.repeat(37));
    expect(component.canSaveName()).toBe(false);
  });

  it('lets the working deck become the first named version', async () => {
    const { fixture, component, api } = await setup();
    const draft: DeckVersion = { ...active, name: '', isDraft: true };
    api.list.mockReturnValue(of({ activeVersionId: draft.id, versions: [] }));
    api.detail.mockReturnValue(of({ version: draft, changes: [], cardNames: {} }));
    await component.reload();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.version-select')).toBeNull();
    expect(fixture.nativeElement.querySelector('.working-deck')).toBeTruthy();
    component.startCreate();
    component.name.set('My first version');
    api.create.mockReturnValue(of({ activeVersionId: draft.id, versions: [{ ...draft, name: 'My first version', isDraft: false }] }));
    await component.saveName();
    expect(api.create).toHaveBeenCalledWith('deck', 'My first version', draft.id, draft.revision);
    expect(component.selectedId()).toBe(draft.id);
  });

  it('shows short change lists directly and confirms restoration in a dialog', async () => {
    const { fixture, component } = await setup();
    const change = { id: 'change', at: active.createdAt, kind: 'edit' as const, cards: [
      { i: 'a', s: 'main' as const, b: 1, a: 2 },
      { i: 'b', s: 'main' as const, b: 0, a: 1 },
    ] };
    component.detail.set({ version: active, changes: [change], cardNames: { a: 'Forest', b: 'Island' } });
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelectorAll('.change li').length).toBe(2);
    expect(fixture.nativeElement.querySelector('.change details')).toBeNull();
    component.pending.set({ kind: 'restore', version: active, changeId: change.id });
    fixture.detectChanges();
    const dialog = fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement;
    const rows = dialog.querySelectorAll('.restore-comparison tbody tr');
    expect(rows.length).toBe(2);
    expect(rows[0].querySelectorAll('td')[0].textContent).toContain('2×');
    expect(rows[0].querySelectorAll('td')[1].textContent).toContain('1×');
    expect(rows[1].querySelectorAll('td')[1].textContent).toContain('0×');
    expect(dialog.textContent).toContain('Forest');
    component.cancel();
    component.detail.set({ version: active, changes: [{ ...change, cards: [
      ...change.cards, { i: 'c', s: 'main', b: 0, a: 1 },
    ] }], cardNames: {} });
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.change details summary')).toBeTruthy();
    component.pending.set({ kind: 'restore', version: active, changeId: change.id });
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="dialog"] .restore-details summary')).toBeTruthy();
  });

  it('explains and prevents restoring a point that leaves the deck unchanged', async () => {
    const { fixture, component } = await setup();
    component.detail.set({ version: active, cardNames: {}, changes: [
      { id: 'undo', at: active.createdAt, kind: 'edit', cards: [{ i: 'a', s: 'main', b: 2, a: 1 }] },
      { id: 'add', at: active.createdAt, kind: 'edit', cards: [{ i: 'a', s: 'main', b: 1, a: 2 }] },
    ] });
    fixture.detectChanges();
    const buttons = fixture.nativeElement.querySelectorAll('.change-header button') as NodeListOf<HTMLButtonElement>;
    expect(buttons[0].disabled).toBe(false);
    expect(buttons[1].disabled).toBe(true);
    expect(fixture.nativeElement.querySelectorAll('.restore-unavailable').length).toBe(1);
    component.requestRestore(active, 'add');
    expect(component.pending()).toBeNull();
  });

  it('paginates changes in groups of five and returns to the first page when selecting a version', async () => {
    const { fixture, component, api } = await setup();
    const changes = Array.from({ length: 12 }, (_, index) => ({
      id: `change-${index}`, at: active.createdAt, kind: 'edit' as const,
      cards: [{ i: `card-${index}`, s: 'main' as const, b: 0, a: 1 }],
    }));
    component.detail.set({ version: active, changes, cardNames: {} });
    fixture.detectChanges();

    const pageButtons = () => fixture.nativeElement.querySelectorAll('.pagination-button') as NodeListOf<HTMLButtonElement>;
    const entries = () => fixture.nativeElement.querySelectorAll('.change') as NodeListOf<HTMLElement>;
    expect(entries().length).toBe(5);
    expect(entries()[0].textContent).toContain('card-0');
    expect(pageButtons()[0].disabled).toBe(true);

    pageButtons()[1].click();
    fixture.detectChanges();
    expect(entries().length).toBe(5);
    expect(entries()[0].textContent).toContain('card-5');
    pageButtons()[1].click();
    fixture.detectChanges();
    expect(entries().length).toBe(2);
    expect(entries()[0].textContent).toContain('card-10');
    expect(pageButtons()[1].disabled).toBe(true);
    expect(component.restorableChangeIds().has('change-11')).toBe(true);

    api.detail.mockReturnValue(of({ version: alternative, changes, cardNames: {} }));
    await component.select(alternative.id);
    fixture.detectChanges();
    expect(entries().length).toBe(5);
    expect(entries()[0].textContent).toContain('card-0');
    expect(pageButtons()[0].disabled).toBe(true);
  });

  it('hides pagination when all changes fit on one page', async () => {
    const { fixture, component } = await setup();
    component.detail.set({ version: active, cardNames: {}, changes: Array.from({ length: 5 }, (_, index) => ({
      id: `change-${index}`, at: active.createdAt, kind: 'edit' as const, cards: [],
    })) });
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelectorAll('.change').length).toBe(5);
    expect(fixture.nativeElement.querySelector('app-pagination')).toBeNull();
  });

  it('shows version and change times in 24-hour format', async () => {
    const { fixture, component } = await setup();
    const timestamp = new Date(2026, 0, 1, 17, 4, 5).toISOString();
    const version = { ...active, updatedAt: timestamp };
    component.versions.set({ activeVersionId: version.id, versions: [version] });
    component.detail.set({ version, cardNames: {}, changes: [
      { id: 'change', at: timestamp, kind: 'edit', cards: [] },
    ] });
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.version-copy small')?.textContent).toContain('17:04:05');
    expect(fixture.nativeElement.querySelector('.change-title small')?.textContent).toContain('17:04:05');
  });

  it('reloads after a revision conflict and retains a visible error', async () => {
    const { component, api } = await setup();
    api.activate.mockReturnValueOnce(throwError(() => new HttpErrorResponse({ status: 409 })));
    component.pending.set({ kind: 'activate', version: alternative });
    await component.confirm();
    expect(api.list).toHaveBeenCalledOnce();
    expect(component.error()).toBe('deckVersions.conflict');
    expect(component.busy()).toBe(false);
  });
});
