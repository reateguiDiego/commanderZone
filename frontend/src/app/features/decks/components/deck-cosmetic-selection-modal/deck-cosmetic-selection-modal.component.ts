import { ChangeDetectionStrategy, Component, computed, effect, input, output, signal } from '@angular/core';
import { AppModalComponent } from '../../../../shared/ui/app-modal/app-modal.component';
import {
  DEFAULT_PLAYMAT_PATH,
  playmatNameFromPath,
  playmatPathFromName,
} from '../../deck-list/components/create-playmat-spoiler/create-playmat-spoiler.component';
import {
  DEFAULT_SLEEVE_PATH,
  sleeveNameFromPath,
  sleevePathFromName,
} from '../../deck-list/components/create-sleeve-spoiler/create-sleeve-spoiler.component';
import { DeckCosmeticSelectionComponent, isCosmeticSelectionExpanded, type CosmeticTier, type DeckCosmeticSelectionKind } from '../deck-cosmetic-selection/deck-cosmetic-selection.component';
import { type DeckCosmeticsUpdate } from '../../models/deck-editor.models';

@Component({
  selector: 'app-deck-cosmetic-selection-modal',
  imports: [AppModalComponent, DeckCosmeticSelectionComponent],
  templateUrl: './deck-cosmetic-selection-modal.component.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckCosmeticSelectionModalComponent {
  readonly kind = input<DeckCosmeticSelectionKind | null>(null);
  readonly backgroundName = input<string | null>(null);
  readonly sleevesName = input<string | null>(null);
  readonly closed = output<void>();
  readonly selectionChange = output<DeckCosmeticsUpdate>();

  readonly selectedPath = computed(() => {
    switch (this.kind()) {
      case 'playmat':
        return playmatPathFromName(this.backgroundName());
      case 'sleeve':
        return sleevePathFromName(this.sleevesName());
      default:
        return DEFAULT_PLAYMAT_PATH;
    }
  });
  readonly draftPath = signal(DEFAULT_PLAYMAT_PATH);
  readonly cosmeticTier = signal<CosmeticTier>('free');
  readonly selectionExpanded = computed(() => isCosmeticSelectionExpanded(this.kind(), this.cosmeticTier()));
  readonly editorTitle = computed(() => this.kind() === 'sleeve'
    ? 'deckBuilder.deckList.sleeve'
    : 'deckBuilder.deckList.playmat');

  constructor() {
    effect(() => {
      if (this.kind() !== null) {
        this.draftPath.set(this.selectedPath());
      }
    });
  }

  selectPath(path: string): void {
    this.draftPath.set(path);
  }

  close(): void {
    this.cosmeticTier.set('free');
    this.draftPath.set(this.selectedPath());
    this.closed.emit();
  }

  saveSelection(): void {
    this.cosmeticTier.set('free');
    if (this.kind() === 'playmat') {
      this.selectionChange.emit({ backgroundName: playmatNameFromPath(this.draftPath()) });
    } else if (this.kind() === 'sleeve') {
      this.selectionChange.emit({ sleevesName: sleeveNameFromPath(this.draftPath()) });
    }

    this.closed.emit();
  }
}
