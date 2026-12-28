import { ChangeDetectionStrategy, Component, HostListener, computed, inject, signal } from '@angular/core';
import { AuthStore } from '../../../core/auth/auth.store';
import { MulliganRule } from '../../../core/models/game.model';
import { RuntimeTranslatePipe } from '../../../core/localization/runtime-translate.pipe';
import { FormatSelectComponent } from '../../../shared/components/format-select/format-select.component';
import { AppModalComponent } from '../../../shared/ui/app-modal/app-modal.component';
import { ToggleComponent } from '../../../shared/ui/toggle/toggle.component';
import { PlaytestLaunchService, PlaytestSetupRequest } from './playtest-launch.service';
import { DEFAULT_PLAYTEST_MULLIGAN, PLAYTEST_MULLIGAN_RULES } from './playtest-mulligan-config';
import { PlaytestPersistenceService } from './playtest-persistence.service';
import { PlaytestSummaryComponent } from './playtest-summary.component';

@Component({
  selector: 'app-playtest-setup-modal',
  imports: [AppModalComponent, FormatSelectComponent, ToggleComponent, RuntimeTranslatePipe, PlaytestSummaryComponent],
  templateUrl: './playtest-setup-modal.component.html',
  styleUrl: './playtest-setup-modal.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PlaytestSetupModalComponent {
  readonly launch = inject(PlaytestLaunchService);
  private readonly auth = inject(AuthStore);
  private readonly persistence = inject(PlaytestPersistenceService);
  private readonly acceptedRequest = signal<PlaytestSetupRequest | null>(null);
  private readonly storageRevision = signal(0);
  readonly existing = computed(() => {
    this.storageRevision();
    const request = this.launch.setupRequest();
    const userId = this.auth.user()?.id;
    if (!request || request === this.acceptedRequest() || !userId) return null;
    return this.persistence.savedSummary(userId);
  });
  readonly rule = signal<MulliganRule>(DEFAULT_PLAYTEST_MULLIGAN.rule);
  readonly firstFree = signal(DEFAULT_PLAYTEST_MULLIGAN.firstMulliganFree);
  readonly ruleDescriptionKey = computed(() => `shared.text.mulliganDescriptions.${this.rule().toLowerCase()}`);
  readonly options = PLAYTEST_MULLIGAN_RULES.map(rule => ({ id: rule, labelKey: `shared.text.${rule.toLowerCase()}` }));

  @HostListener('window:storage', ['$event'])
  onStorage(event: StorageEvent): void {
    const userId = this.auth.user()?.id;
    if (userId && this.persistence.isSessionStorageChange(event.key, userId)) {
      this.storageRevision.update(value => value + 1);
    }
  }

  startNew(): void {
    this.acceptedRequest.set(this.launch.setupRequest());
  }

  continueExisting(): void {
    const existing = this.existing();
    const userId = this.auth.user()?.id;
    const savedId = userId ? this.persistence.savedSessionId(userId) : null;
    if (!existing || savedId !== existing.sessionId) {
      this.storageRevision.update(value => value + 1);
      return;
    }
    this.reset();
    this.launch.resume(existing.sessionId);
  }

  primaryAction(): void {
    if (this.existing()) this.startNew();
    else this.confirm();
  }

  secondaryAction(): void {
    if (this.existing()) this.continueExisting();
    else this.cancel();
  }

  selectRule(value: string): void {
    const rule = PLAYTEST_MULLIGAN_RULES.find(candidate => candidate === value);
    if (rule) this.rule.set(rule);
  }

  cancel(): void {
    this.launch.cancelConfiguration();
    this.reset();
  }

  confirm(): void {
    this.launch.confirmConfiguration({ rule: this.rule(), firstMulliganFree: this.firstFree() });
    this.reset();
  }

  private reset(): void {
    this.acceptedRequest.set(null);
    this.rule.set(DEFAULT_PLAYTEST_MULLIGAN.rule);
    this.firstFree.set(DEFAULT_PLAYTEST_MULLIGAN.firstMulliganFree);
  }
}
