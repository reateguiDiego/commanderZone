import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';
import { RuntimeTranslatePipe } from '../../../core/localization/runtime-translate.pipe';
import { TooltipComponent } from '../../../shared/ui/tooltip/tooltip.component';
import {
  PLAYMAT_OPTIONS,
  playmatPathFromName,
} from '../deck-list/components/create-playmat-spoiler/create-playmat-spoiler.component';
import {
  SLEEVE_OPTIONS,
  sleevePathFromName,
} from '../deck-list/components/create-sleeve-spoiler/create-sleeve-spoiler.component';
import { type DeckCosmeticSelectionKind } from '../components/deck-cosmetic-selection/deck-cosmetic-selection.component';

@Component({
  selector: 'app-deck-cosmetics-section',
  imports: [LucideAngularModule, RuntimeTranslatePipe, TooltipComponent],
  templateUrl: './deck-cosmetics-section.component.html',
  styleUrl: './deck-cosmetics-section.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckCosmeticsSectionComponent {
  readonly backgroundName = input<string | null>();
  readonly sleevesName = input<string | null>();
  readonly interactive = input(true);
  readonly saving = input(false);
  readonly selectionRequested = output<DeckCosmeticSelectionKind>();
  readonly selectedPlaymatPath = computed(() => playmatPathFromName(this.backgroundName()));
  readonly selectedSleevePath = computed(() => sleevePathFromName(this.sleevesName()));
  readonly selectedPlaymatIsPremium = computed(() =>
    PLAYMAT_OPTIONS.find((playmat) => playmat.path === this.selectedPlaymatPath())?.premium ?? false,
  );
  readonly selectedSleeveIsPremium = computed(() =>
    SLEEVE_OPTIONS.find((sleeve) => sleeve.path === this.selectedSleevePath())?.premium ?? false,
  );

  openPlaymatEditor(): void {
    if (!this.saving()) {
      this.selectionRequested.emit('playmat');
    }
  }

  openSleeveEditor(): void {
    if (!this.saving()) {
      this.selectionRequested.emit('sleeve');
    }
  }
}
