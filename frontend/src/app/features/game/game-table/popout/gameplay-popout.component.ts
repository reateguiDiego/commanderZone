import { AfterViewInit, ChangeDetectionStrategy, Component, ElementRef, OnDestroy, effect, inject, input, output, signal } from '@angular/core';
import { RuntimeTranslatePipe } from '../../../../core/localization/runtime-translate.pipe';
import { LucideAngularModule } from 'lucide-angular';
import { CzButtonDirective } from '../../../../shared/ui/button/button.directive';
import { GameplayPopoutService, type GameplayPopoutKind } from './gameplay-popout.service';
import { prepareGameplayPopout } from './gameplay-popout-window';
import {
  createActivityPopoutName,
  forgetActivityPopout,
  markActivityPopout,
  recoverActivityPopout,
  rememberActivityPopout,
} from './activity-popout-session';
import {
  createModalPopoutName, forgetModalPopout, recoverModalPopout, rememberModalPopout, type ModalPopoutContext,
} from './modal-popout-session';

const WINDOW_SIZES: Record<GameplayPopoutKind, string> = {
  zone: 'width=900,height=720',
  tokens: 'width=820,height=680',
  activity: 'width=1280,height=800',
};

@Component({
  selector: 'app-gameplay-popout',
  imports: [RuntimeTranslatePipe, CzButtonDirective, LucideAngularModule],
  templateUrl: './gameplay-popout.component.html',
  styleUrl: './gameplay-popout.component.scss',
  host: { '[class.is-detached]': 'detached()' },
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class GameplayPopoutComponent implements AfterViewInit, OnDestroy {
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly popouts = inject(GameplayPopoutService);
  private popup: Window | null = null;
  private marker: Comment | null = null;
  private stopStyles: (() => void) | null = null;
  private closeCheck: number | null = null;
  private pageHide: (() => void) | null = null;
  private activityName: string | null = null;
  private leavingDocument = false;
  private destroyed = false;
  private readonly onPageHide = (): void => { this.leavingDocument = true; };
  private readonly onPageShow = (): void => { this.leavingDocument = false; };
  private modalName: string | null = null;

  readonly popoutKind = input.required<GameplayPopoutKind>();
  readonly modalContext = input<ModalPopoutContext | null>(null);
  readonly allowDetach = input(true);
  readonly detachedChanged = output<boolean>();

  constructor() {
    effect(() => {
      if (!this.allowDetach() && this.popup) this.restore();
    });
  }
  readonly detached = signal(false);
  readonly unavailable = signal(false);

  ngAfterViewInit(): void {
    if (typeof window === 'undefined') return;
    window.addEventListener('pagehide', this.onPageHide);
    window.addEventListener('pageshow', this.onPageShow);
    queueMicrotask(() => {
      if (this.destroyed || !this.allowDetach() || this.popup) return;
      const kind = this.popoutKind();
      if (kind === 'activity') {
        const popup = recoverActivityPopout();
        if (popup) this.attachPopup(popup, popup.name, true);
      } else {
        const recovered = recoverModalPopout(kind);
        if (recovered && this.matchesContext(recovered.session.context, this.modalContext())) {
          this.attachPopup(recovered.popup, recovered.session.name, true, recovered.session.context);
        }
      }
    });
  }

  open(): void {
    if (!this.allowDetach() || this.destroyed || typeof window === 'undefined') return;
    const context = this.modalContext();
    if (this.popup && !this.popup.closed) {
      this.popup.focus();
      return;
    }
    if (this.popoutKind() !== 'activity') this.popouts.restoreTransient();
    if (this.popoutKind() !== 'activity' && (!context || context.kind !== this.popoutKind())) return;
    if (this.popoutKind() === 'activity') {
      const existing = recoverActivityPopout();
      if (existing) {
        this.attachPopup(existing, existing.name, true);
        return;
      }
    }
    const name = this.popoutKind() === 'activity' ? createActivityPopoutName() : createModalPopoutName();
    let popup: Window | null;
    try {
      popup = window.open('', name, `popup,${WINDOW_SIZES[this.popoutKind()]}`);
    } catch {
      this.unavailable.set(true);
      return;
    }
    if (!popup) {
      this.unavailable.set(true);
      return;
    }

    this.attachPopup(popup, name, false, context);
  }

  private matchesContext(saved: ModalPopoutContext, current: ModalPopoutContext | null): boolean {
    if (!current || saved.kind !== current.kind || saved.playerId !== current.playerId) return false;
    return saved.kind === 'zone' && current.kind === 'zone' ? saved.zone === current.zone
      : saved.kind === 'tokens' && current.kind === 'tokens' && saved.search === current.search;
  }

  private attachPopup(popup: Window, name: string, recovering: boolean, context: ModalPopoutContext | null = null): void {
    try {
      if (recovering) {
        popup.document.head.replaceChildren();
        popup.document.body.replaceChildren();
        popup.document.body.removeAttribute('style');
        popup.document.body.className = '';
      }
      this.stopStyles = prepareGameplayPopout(popup, this.host, this.popoutKind() === 'activity' ? 'workspace' : 'modal');
      this.marker = this.host.ownerDocument.createComment('gameplay-popout');
      this.host.before(this.marker);
      this.popup = popup;
      popup.document.body.appendChild(this.host);
      if (this.popoutKind() === 'activity') {
        this.activityName = name;
        markActivityPopout(popup);
        rememberActivityPopout(name);
      } else if (context) {
        this.modalName = name;
        rememberModalPopout(name, context, popup);
      }
      this.unavailable.set(false);
      this.detached.set(true);
      this.popouts.register(popup, this.popoutKind(), () => this.restore());
      this.detachedChanged.emit(true);
      this.pageHide = () => this.restore(false);
      popup.addEventListener('pagehide', this.pageHide);
      this.closeCheck = window.setInterval(() => {
        if (popup.closed) this.restore(false);
      }, 500);
    } catch {
      this.restore();
      popup.close();
      this.unavailable.set(true);
    }
  }

  restore(closeWindow = true): void {
    this.releasePopup(closeWindow, false);
  }

  private releasePopup(closeWindow: boolean, preserveActivity: boolean): void {
    const popup = this.popup;
    const wasDetached = this.detached();
    if (this.closeCheck !== null) window.clearInterval(this.closeCheck);
    this.closeCheck = null;
    this.stopStyles?.();
    this.stopStyles = null;
    if (popup && this.pageHide) popup.removeEventListener('pagehide', this.pageHide);
    this.pageHide = null;
    if (popup) this.popouts.release(popup);
    this.popup = null;
    if (this.activityName && !preserveActivity) forgetActivityPopout(this.activityName);
    this.activityName = null;
    if (this.modalName && !preserveActivity) forgetModalPopout(this.modalName);
    this.modalName = null;
    if (!this.destroyed && this.marker?.parentNode) this.marker.replaceWith(this.host);
    else this.marker?.remove();
    this.marker = null;
    this.detached.set(false);
    if (wasDetached && !preserveActivity) this.detachedChanged.emit(false);
    if (closeWindow && popup && !popup.closed) popup.close();
  }

  ngOnDestroy(): void {
    this.destroyed = true;
    if (typeof window !== 'undefined') {
      window.removeEventListener('pagehide', this.onPageHide);
      window.removeEventListener('pageshow', this.onPageShow);
    }
    const wasDetached = this.popup !== null;
    const preserveActivity = this.leavingDocument && wasDetached;
    this.releasePopup(!preserveActivity, preserveActivity);
    if (wasDetached && !preserveActivity) this.host.remove();
  }
}
