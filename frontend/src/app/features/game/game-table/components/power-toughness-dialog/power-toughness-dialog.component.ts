import { RuntimeTranslatePipe } from '../../../../../core/localization/runtime-translate.pipe';
import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { CzButtonDirective } from '../../../../../shared/ui/button/button.directive';

export interface PowerToughnessDialogValueChange {
  readonly stat: 'power' | 'toughness';
  readonly value: string;
}

@Component({
  selector: 'app-power-toughness-dialog',
  imports: [RuntimeTranslatePipe, CzButtonDirective],
  templateUrl: './power-toughness-dialog.component.html',
  styleUrl: './power-toughness-dialog.component.scss',
  host: { '[class.playtest]': 'playtest()' },
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PowerToughnessDialogComponent {
  readonly playtest = input(false);
  readonly cardName = input.required<string>();
  readonly power = input.required<string>();
  readonly toughness = input.required<string>();
  readonly invalid = input(false);

  readonly valueChanged = output<PowerToughnessDialogValueChange>();
  readonly confirmed = output<void>();
  readonly cancelled = output<void>();

  update(stat: 'power' | 'toughness', value: string): void {
    this.valueChanged.emit({ stat, value });
  }
}
