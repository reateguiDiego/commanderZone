import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';
import { RuntimeTranslatePipe } from '../../../core/localization/runtime-translate.pipe';

export type DeckCosmeticSelectionKind = 'playmat' | 'sleeve';

@Component({
  selector: 'app-deck-cosmetics-preview',
  imports: [LucideAngularModule, RuntimeTranslatePipe],
  templateUrl: './deck-cosmetics-preview.component.html',
  styleUrl: './deck-cosmetics-preview.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckCosmeticsPreviewComponent {
  readonly playmatPath = input.required<string>();
  readonly sleevePath = input.required<string>();
  readonly playmatPremium = input(false);
  readonly sleevePremium = input(false);
  readonly showTitle = input(false);
  readonly interactive = input(true);
  readonly disabled = input(false);
  readonly selectionRequested = output<DeckCosmeticSelectionKind>();

  readonly previews = computed(() => [
    {
      kind: 'playmat' as const,
      path: this.playmatPath(),
      premium: this.playmatPremium(),
      label: 'deckBuilder.deckList.playmat',
      editLabel: 'deckBuilder.deckList.editPlaymat',
    },
    {
      kind: 'sleeve' as const,
      path: this.sleevePath(),
      premium: this.sleevePremium(),
      label: 'deckBuilder.deckList.sleeve',
      editLabel: 'deckBuilder.deckList.editSleeve',
    },
  ]);
}
