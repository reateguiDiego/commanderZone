import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { LucideAngularModule, Play } from 'lucide-angular';
import { DeviceProfileService } from '../../services/device-profile.service';
import { CzButtonDirective } from '../button/button.directive';

export function isPlaytestAvailable(device: DeviceProfileService): boolean {
  return device.isDesktop() && device.isDesktopLayout() && device.hasHover();
}

@Component({
  selector: 'app-playtest-button',
  imports: [LucideAngularModule, CzButtonDirective],
  templateUrl: './playtest-button.component.html',
  styleUrl: './playtest-button.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[class.is-unavailable]': '!available()' },
})
export class PlaytestButtonComponent {
  private readonly device = inject(DeviceProfileService);
  private readonly destroyRef = inject(DestroyRef);
  private noticeTimeout: ReturnType<typeof setTimeout> | null = null;
  readonly available = computed(() => isPlaytestAvailable(this.device));
  readonly playIcon = Play;
  readonly noticeVisible = signal(false);

  constructor() {
    this.destroyRef.onDestroy(() => {
      if (this.noticeTimeout !== null) {
        clearTimeout(this.noticeTimeout);
      }
    });
  }

  showNotice(): void {
    if (this.noticeTimeout !== null) {
      clearTimeout(this.noticeTimeout);
    }
    this.noticeVisible.set(true);
    this.noticeTimeout = setTimeout(() => {
      this.noticeVisible.set(false);
      this.noticeTimeout = null;
    }, 3000);
  }
}
