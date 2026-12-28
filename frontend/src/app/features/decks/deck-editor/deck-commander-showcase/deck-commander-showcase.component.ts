import { RuntimeTranslatePipe } from '../../../../core/localization/runtime-translate.pipe';
import { ChangeDetectionStrategy, Component, effect, inject, input } from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';
import { ManaSymbolsComponent } from '../../../../shared/mana/mana-symbols/mana-symbols.component';
import { Card } from '../../../../core/models/card.model';
import { DeckCard } from '../../../../core/models/deck.model';
import { DeckCardMenuComponent } from '../deck-card-menu/deck-card-menu.component';
import { runDeckFaceToggleAnimation } from '../deck-face-toggle-animation';
import { DECK_VIEW_STORE } from '../deck-view-store.token';
import { CardFaceImageComponent } from '../../../../shared/components/card-face-image/card-face-image.component';
import { GameChangerIconComponent } from '../../../../shared/ui/game-changer-icon/game-changer-icon.component';

@Component({
  selector: 'app-deck-commander-showcase',
  imports: [RuntimeTranslatePipe, LucideAngularModule, ManaSymbolsComponent, DeckCardMenuComponent, CardFaceImageComponent, GameChangerIconComponent],
  templateUrl: './deck-commander-showcase.component.html',
  styleUrl: './deck-commander-showcase.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckCommanderShowcaseComponent {
  readonly invalidEntryIds = input<ReadonlySet<string>>(new Set());
  readonly entries = input<readonly DeckCard[]>([]);
  readonly interactive = input(true);
  readonly store = inject(DECK_VIEW_STORE);

  constructor() {
    effect(() => {
      this.store.ensureCardImages(this.entries());
    });
  }

  stopFaceTogglePointer(event: PointerEvent): void {
    event.stopPropagation();
  }

  toggleCardFace(event: MouseEvent, card: Card): void {
    event.preventDefault();
    event.stopPropagation();
    this.store.toggleCardFace(event, card, { updatePreview: false });
    runDeckFaceToggleAnimation(event.currentTarget, 'card-image');
  }
}
