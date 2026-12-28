import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';
import { RuntimeTranslatePipe } from '../../../core/localization/runtime-translate.pipe';
import { CzButtonDirective } from '../button/button.directive';

@Component({
  selector: 'app-window-action',
  imports: [LucideAngularModule, RuntimeTranslatePipe, CzButtonDirective],
  templateUrl: './window-action.component.html',
  styleUrl: './window-action.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WindowActionComponent {
  readonly mode = input<'open' | 'return'>('open');
  readonly pressed = output<void>();
}
