import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';
import { RuntimeTranslatePipe } from '../../../core/localization/runtime-translate.pipe';
import { TooltipComponent } from '../../ui/tooltip/tooltip.component';

@Component({
  selector: 'app-deck-status',
  imports: [LucideAngularModule, RuntimeTranslatePipe, TooltipComponent],
  templateUrl: './deck-status.component.html',
  styleUrl: './deck-status.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckStatusComponent {
  readonly invalid = input(false);
  readonly tooltip = input<string | null>(null);
}
