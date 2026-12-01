import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { CreatePlaymatSpoilerComponent } from '../../deck-list/components/create-playmat-spoiler/create-playmat-spoiler.component';
import { CreateSleeveSpoilerComponent } from '../../deck-list/components/create-sleeve-spoiler/create-sleeve-spoiler.component';

export type DeckCosmeticSelectionKind = 'playmat' | 'sleeve';

@Component({
  selector: 'app-deck-cosmetic-selection',
  imports: [CreatePlaymatSpoilerComponent, CreateSleeveSpoilerComponent],
  templateUrl: './deck-cosmetic-selection.component.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckCosmeticSelectionComponent {
  readonly kind = input.required<DeckCosmeticSelectionKind>();
  readonly selectedPath = input.required<string>();
  readonly initialPath = input.required<string>();
  readonly pathChange = output<string>();
  readonly save = output<void>();
}
