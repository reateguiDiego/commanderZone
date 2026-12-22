import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { DeckVisibility } from '../../../core/models/deck.model';
import { RuntimeTranslatePipe } from '../../../core/localization/runtime-translate.pipe';
import { TooltipComponent } from '../../ui/tooltip/tooltip.component';
import { LucideAngularModule } from 'lucide-angular';

@Component({
  selector: 'app-deck-visibility-pill',
  imports: [RuntimeTranslatePipe, TooltipComponent, LucideAngularModule],
  templateUrl: './deck-visibility-pill.component.html',
  styleUrl: './deck-visibility-pill.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckVisibilityPillComponent {
  readonly visibility = input<DeckVisibility>('private');
  readonly tooltipKey = input<string | null>(null);
  readonly initialTooltipPreview = input(false);
  readonly labelKey = computed(() => this.visibility() === 'public' ? 'shared.text.public' : 'shared.text.private');
}
