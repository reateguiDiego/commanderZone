import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';

@Component({
  selector: 'app-deck-header-edit-control',
  imports: [LucideAngularModule],
  templateUrl: './deck-header-edit-control.component.html',
  styleUrl: './deck-header-edit-control.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckHeaderEditControlComponent {
  readonly ariaLabel = input.required<string>();
  readonly disabled = input(false);
  readonly activate = output<void>();
}
