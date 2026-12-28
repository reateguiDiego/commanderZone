import { ChangeDetectionStrategy, Component, HostListener, computed, inject, signal } from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';
import { AuthStore } from '../../../../../core/auth/auth.store';
import { RuntimeTranslatePipe } from '../../../../../core/localization/runtime-translate.pipe';
import { PlaytestLaunchService } from '../../../../game/playtest/playtest-launch.service';
import { PlaytestPersistenceService } from '../../../../game/playtest/playtest-persistence.service';
import { PlaytestSummaryComponent } from '../../../../game/playtest/playtest-summary.component';
import { CzButtonDirective } from '../../../../../shared/ui/button/button.directive';

@Component({
  selector: 'app-dashboard-playtest-notice',
  imports: [LucideAngularModule, RuntimeTranslatePipe, PlaytestSummaryComponent, CzButtonDirective],
  templateUrl: './dashboard-playtest-notice.component.html',
  styleUrl: './dashboard-playtest-notice.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DashboardPlaytestNoticeComponent {
  private readonly auth = inject(AuthStore);
  private readonly persistence = inject(PlaytestPersistenceService);
  private readonly launch = inject(PlaytestLaunchService);
  private readonly storageRevision = signal(0);
  readonly failedArtwork = signal<string | null>(null);

  readonly notice = computed(() => {
    this.storageRevision();
    const userId = this.auth.user()?.id;
    return userId ? this.persistence.savedSummary(userId) : null;
  });

  @HostListener('window:storage', ['$event'])
  onStorage(event: StorageEvent): void {
    const userId = this.auth.user()?.id;
    if (userId && this.persistence.isSessionStorageChange(event.key, userId)) {
      this.storageRevision.update(value => value + 1);
    }
  }

  deletePlaytest(): void {
    const notice = this.notice();
    if (!notice) return;
    this.persistence.clear(notice.userId, notice.sessionId);
    this.launch.forget(notice.sessionId);
    this.storageRevision.update(value => value + 1);
  }

  resumePlaytest(): void {
    const notice = this.notice();
    if (notice) this.launch.resume(notice.sessionId);
  }

}
