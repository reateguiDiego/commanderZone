import { RuntimeTranslatePipe } from '../../../../../core/localization/runtime-translate.pipe';
import { afterRenderEffect, ChangeDetectionStrategy, Component, ElementRef, OnDestroy, input, output, viewChild } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { GameCardInstance } from '../../../../../core/models/game.model';
import { type DetachedCardPreviewRequest, previewRectFromElement } from '../../models/card-preview.model';
import { CardSpoilerGridComponent } from '../card-spoiler-grid/card-spoiler-grid.component';
import { ZoneModalState } from '../../state/zones/game-table-zone-modal.state';
import { CzButtonDirective } from '../../../../../shared/ui/button/button.directive';
import { CloseButtonComponent } from '../../../../../shared/ui/close-button/close-button.component';
import { WindowActionComponent } from '../../../../../shared/ui/window-action/window-action.component';
import { FormatSelectComponent, type FormatSelectOption } from '../../../../../shared/components/format-select/format-select.component';

const CARD_TYPE_OPTIONS: readonly FormatSelectOption[] = [
  { id: '', labelKey: 'shared.text.allTypes' },
  { id: 'creature', labelKey: 'shared.text.creatures' },
  { id: 'instant', labelKey: 'shared.text.instants' },
  { id: 'sorcery', labelKey: 'shared.text.sorceries' },
  { id: 'artifact', labelKey: 'shared.text.artifacts' },
  { id: 'enchantment', labelKey: 'shared.text.enchantments' },
  { id: 'planeswalker', labelKey: 'shared.text.planeswalkers' },
  { id: 'land', labelKey: 'shared.text.lands' },
];

@Component({
  selector: 'app-zone-modal',
  imports: [RuntimeTranslatePipe, FormsModule, CardSpoilerGridComponent, CzButtonDirective, CloseButtonComponent, WindowActionComponent, FormatSelectComponent],
  templateUrl: './zone-modal.component.html',
  styleUrl: './zone-modal.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ZoneModalComponent implements OnDestroy {
  private searchDebounceHandle?: number;
  private readonly searchDebounceMs = 250;
  private readonly closeButton = viewChild<ElementRef<HTMLButtonElement>>('zoneClose');
  private libraryFocused = false;

  readonly modal = input.required<ZoneModalState>();
  readonly playtest = input(false);
  readonly externalDrag = input(false);
  readonly previewEnabled = input(false);
  readonly showWindowAction = input(false);
  readonly windowActionMode = input<'open' | 'return'>('open');
  readonly windowRequested = output<void>();
  readonly cardImage = input.required<(card: GameCardInstance) => string | null>();
  readonly cardTypeOptions = CARD_TYPE_OPTIONS;

  readonly close = output<void>();
  readonly filterChanged = output<Partial<Pick<ZoneModalState, 'type' | 'search'>>>();
  readonly cardSelected = output<GameCardInstance>();
  readonly previewRequested = output<DetachedCardPreviewRequest>();
  readonly previewHidden = output<void>();
  readonly cardsReordered = output<readonly GameCardInstance[]>();
  readonly cardMenuOpened = output<{ event: MouseEvent; card: GameCardInstance }>();
  readonly externalDragStarted = output<{ event: DragEvent; card: GameCardInstance }>();
  readonly externalDragEnded = output<void>();

  constructor() {
    afterRenderEffect(() => {
      if (this.modal().zone !== 'library') {
        this.libraryFocused = false;
        return;
      }
      const button = this.closeButton()?.nativeElement;
      if (button && !this.libraryFocused) {
        this.libraryFocused = true;
        button.focus({ preventScroll: true });
      }
    });
  }

  showCardPreview(request: { event: MouseEvent; card: GameCardInstance }): void {
    const target = request.event.currentTarget as Element | null;
    const modal = this.modal();
    this.previewRequested.emit({
      preview: {
        card: request.card, playerId: modal.playerId, zone: modal.zone,
        sourceRect: previewRectFromElement(target),
      },
      viewport: target?.ownerDocument.defaultView ?? null,
    });
  }

  trapLibraryTab(event: KeyboardEvent): void {
    if (this.modal().zone !== 'library' || event.key !== 'Tab') return;
    const panel = event.currentTarget as HTMLElement;
    const controls = Array.from(panel.querySelectorAll<HTMLElement>(
      'button:not([disabled]), input:not([disabled]):not([type="hidden"]), select:not([disabled]), [tabindex]:not([tabindex="-1"])',
    )).filter(element => element.getClientRects().length > 0);
    const first = controls[0];
    const last = controls[controls.length - 1];
    if (event.shiftKey && document.activeElement === first && last) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last && first) {
      event.preventDefault();
      first.focus();
    }
  }

  ngOnDestroy(): void {
    if (this.searchDebounceHandle !== undefined) {
      window.clearTimeout(this.searchDebounceHandle);
    }
  }

  stopClick(event: MouseEvent): void {
    event.stopPropagation();
  }

  updateType(type: string): void {
    this.filterChanged.emit({ type });
  }

  updateSearch(search: string): void {
    if (this.searchDebounceHandle !== undefined) {
      window.clearTimeout(this.searchDebounceHandle);
    }

    this.searchDebounceHandle = window.setTimeout(() => {
      this.searchDebounceHandle = undefined;
      this.filterChanged.emit({ search });
    }, this.searchDebounceMs);
  }
}
