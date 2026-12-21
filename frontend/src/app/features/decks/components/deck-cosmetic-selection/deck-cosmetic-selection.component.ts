import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { CreatePlaymatSpoilerComponent, PLAYMAT_OPTIONS } from '../../deck-list/components/create-playmat-spoiler/create-playmat-spoiler.component';
import { CreateSleeveSpoilerComponent, SLEEVE_OPTIONS } from '../../deck-list/components/create-sleeve-spoiler/create-sleeve-spoiler.component';
import { type DeckCosmeticSelectionKind } from '../../../../shared/ui/deck-cosmetics-preview/deck-cosmetics-preview.component';

export type { DeckCosmeticSelectionKind } from '../../../../shared/ui/deck-cosmetics-preview/deck-cosmetics-preview.component';
export type CosmeticTier = 'free' | 'premium';

export function isCosmeticSelectionExpanded(kind: DeckCosmeticSelectionKind | null, tier: CosmeticTier): boolean {
  const options = kind === 'playmat' ? PLAYMAT_OPTIONS : kind === 'sleeve' ? SLEEVE_OPTIONS : [];
  return options.filter((option) => option.premium === (tier === 'premium')).length > 4;
}

@Component({
  selector: 'app-deck-cosmetic-selection',
  imports: [CreatePlaymatSpoilerComponent, CreateSleeveSpoilerComponent],
  templateUrl: './deck-cosmetic-selection.component.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckCosmeticSelectionComponent {
  readonly kind = input.required<DeckCosmeticSelectionKind>();
  readonly selectedPath = input.required<string>();
  readonly pathChange = output<string>();
  readonly tierChange = output<CosmeticTier>();
}
