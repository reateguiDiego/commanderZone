import { ChangeDetectionStrategy, Component } from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';

@Component({
  selector: 'button[czCloseButton]',
  imports: [LucideAngularModule],
  template: '<lucide-icon name="x" size="18" aria-hidden="true" />',
  styleUrl: './close-button.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CloseButtonComponent {}
