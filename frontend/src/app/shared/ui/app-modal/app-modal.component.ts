import {
  afterRenderEffect,
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  EventEmitter,
  inject,
  input,
  Input,
  OnChanges,
  OnDestroy,
  Output,
  SimpleChanges,
  viewChild,
} from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';
import { RuntimeTranslatePipe } from '../../../core/localization/runtime-translate.pipe';
import { BodyScrollLockService } from '../../services/body-scroll-lock.service';
import { PrettyScrollDirective } from '../pretty-scroll/pretty-scroll.directive';
import { CzButtonDirective } from '../button/button.directive';
import { CloseButtonComponent } from '../close-button/close-button.component';
import { BackButtonComponent } from '../back-button/back-button.component';
import { HeroRuleComponent } from '../hero-rule/hero-rule.component';
import { TextFitDirective } from '../text-fit/text-fit.directive';
import { WindowActionComponent } from '../window-action/window-action.component';

@Component({
  selector: 'app-modal',
  imports: [
    LucideAngularModule,
    RuntimeTranslatePipe,
    CzButtonDirective,
    CloseButtonComponent,
    PrettyScrollDirective,
    HeroRuleComponent,
    BackButtonComponent,
    TextFitDirective,
    WindowActionComponent,
  ],
  templateUrl: './app-modal.component.html',
  styleUrl: './app-modal.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AppModalComponent implements OnChanges, OnDestroy {
  private readonly bodyScrollLock = inject(BodyScrollLockService);
  private readonly backdrop = viewChild<ElementRef<HTMLElement>>('backdrop');
  readonly useTopLayer = input(false);
  readonly supportsTopLayer = typeof HTMLElement !== 'undefined' && 'showPopover' in HTMLElement.prototype;

  constructor() {
    afterRenderEffect(() => {
      const backdrop = this.backdrop()?.nativeElement;
      if (this.useTopLayer() && this.supportsTopLayer && backdrop?.isConnected && !backdrop.matches(':popover-open')) {
        backdrop.showPopover();
      }
    });
  }

  @Input() open = false;
  @Input() animateExit = true;
  @Input() title = '';
  @Input() titleIcon = '';
  @Input() ariaLabel = '';
  @Input() message = '';
  @Input() messageParams: Record<string, unknown> | undefined;
  @Input() headerImageSrc: string | null = null;
  @Input() headerImageAlt = '';
  @Input() headerImagePlacement: 'header' | 'body-centered' = 'header';
  @Input() primaryLabel = 'OK';
  @Input() secondaryLabel = 'Cancel';
  @Input() danger = false;
  @Input() success = false;
  @Input() showPrimary = true;
  @Input() showSecondary = true;
  @Input() primaryDisabled = false;
  @Input() secondaryDisabled = false;
  @Input() secondaryVariant: 'primary' | 'secondary' = 'secondary';
  @Input() showBackButton = false;
  @Input() showHeaderAction = false;
  @Input() headerActionLabel = '';
  @Input() showHeaderRule = false;
  @Input() showCloseButton = false;
  @Input() showWindowAction = false;
  @Input() windowActionMode: 'open' | 'return' = 'open';
  @Input() closeLabel = 'Close modal';
  @Input() showTertiary = false;
  @Input() tertiaryLabel = 'Cancel';
  @Input() footerLayout: 'default' | 'split' = 'default';
  @Input() footerNotice = '';
  @Input() lockBodyScroll = true;
  @Input() closeOnBackdrop = false;
  @Input() size: 'default' | 'compact' | 'narrow' | 'wide' = 'default';
  @Input() panelOverflow: 'auto' | 'visible' = 'auto';
  @Input() panelMinHeight: string | null = null;

  @Output() back = new EventEmitter<void>();
  @Output() headerAction = new EventEmitter<void>();
  @Output() close = new EventEmitter<void>();
  @Output() windowRequested = new EventEmitter<void>();
  @Output() tertiary = new EventEmitter<void>();
  @Output() primary = new EventEmitter<void>();
  @Output() secondary = new EventEmitter<void>();

  private scrollLocked = false;

  ngOnChanges(changes: SimpleChanges): void {
    if (!changes['open']) {
      return;
    }

    if (this.open && this.lockBodyScroll) {
      this.lockBodyPageScroll();
    } else {
      this.unlockBodyPageScroll();
    }
  }

  ngOnDestroy(): void {
    this.unlockBodyPageScroll();
  }

  private lockBodyPageScroll(): void {
    if (this.scrollLocked) {
      return;
    }

    this.bodyScrollLock.lock();
    this.scrollLocked = true;
  }

  private unlockBodyPageScroll(): void {
    if (!this.scrollLocked) {
      return;
    }

    this.bodyScrollLock.unlock();
    this.scrollLocked = false;
  }
}
