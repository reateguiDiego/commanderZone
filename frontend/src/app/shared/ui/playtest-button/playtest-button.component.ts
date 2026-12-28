import { ChangeDetectionStrategy, Component, computed, inject, output } from '@angular/core';
import { LucideAngularModule, Play } from 'lucide-angular';
import { DeviceProfileService } from '../../services/device-profile.service';
import { CzButtonDirective } from '../button/button.directive';
import { RuntimeTranslatePipe } from '../../../core/localization/runtime-translate.pipe';

export function isPlaytestAvailable(device: DeviceProfileService): boolean {
  return device.isDesktop() && device.isDesktopLayout() && device.hasHover();
}

@Component({
  selector: 'app-playtest-button',
  imports: [LucideAngularModule, CzButtonDirective, RuntimeTranslatePipe],
  templateUrl: './playtest-button.component.html',
  styleUrl: './playtest-button.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[class.is-unavailable]': '!available()' },
})
export class PlaytestButtonComponent {
  private readonly device = inject(DeviceProfileService);
  readonly playtest = output<void>();
  readonly available = computed(() => isPlaytestAvailable(this.device));
  readonly playIcon = Play;
}
