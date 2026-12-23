import { afterRenderEffect, ChangeDetectionStrategy, Component, DestroyRef, ElementRef, HostListener, inject, input, signal, untracked, viewChild } from '@angular/core';
import { LoadingStore } from '../../../core/loading/loading.store';
import { DeviceProfileService } from '../../services/device-profile.service';

interface TooltipPosition {
  readonly left: number;
  readonly top: number;
}

type TooltipPlacement = 'top' | 'bottom';
type TooltipAlign = 'start' | 'center' | 'end';

const TOOLTIP_OPEN_DELAY_MS = 150;
const TOOLTIP_INITIAL_PREVIEW_MS = 3000;

interface TooltipBounds {
  readonly left: number;
  readonly right: number;
}

@Component({
  selector: 'app-tooltip',
  templateUrl: './tooltip.component.html',
  styleUrl: './tooltip.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TooltipComponent {
  private readonly device = inject(DeviceProfileService);
  private readonly loading = inject(LoadingStore);
  private readonly destroyRef = inject(DestroyRef);
  private readonly trigger = viewChild.required<ElementRef<HTMLElement>>('trigger');
  private readonly bubble = viewChild<ElementRef<HTMLElement>>('bubble');
  private openDelayTimer: number | null = null;
  private positionTimer: number | null = null;
  private previewTimer: number | null = null;
  private previewFinished = false;

  readonly text = input<string | null>(null);
  readonly stretch = input(false);
  readonly initialPreview = input(false);
  readonly hoverActive = input<boolean | null>(null);
  readonly placement = input<TooltipPlacement>('top');
  readonly align = input<TooltipAlign>('center');
  readonly open = signal(false);
  readonly visible = signal(false);
  readonly previewActive = signal(false);
  readonly multiline = signal(false);
  readonly position = signal<TooltipPosition | null>(null);
  readonly effectivePlacement = signal<TooltipPlacement>('top');
  readonly effectiveAlign = signal<TooltipAlign>('center');

  constructor() {
    afterRenderEffect(() => {
      const active = this.hoverActive();
      if (active === null) {
        return;
      }

      const loading = this.loading.active() || this.loading.globalOverlayVisible();
      const canHover = this.device.hasHover();
      untracked(() => active && canHover && !loading ? this.show() : this.hide());
    });
    afterRenderEffect(() => {
      const enabled = this.initialPreview();
      const hasText = !!this.text();
      const loading = enabled && (this.loading.active() || this.loading.globalOverlayVisible());
      untracked(() => this.syncInitialPreview(enabled, hasText, loading));
    });
    this.destroyRef.onDestroy(() => this.clearPendingTimers());
  }

  show(): void {
    if (!this.text() || this.loading.active() || this.loading.globalOverlayVisible()) {
      return;
    }

    this.previewFinished = true;
    if (this.previewActive()) {
      this.previewActive.set(false);
      this.clearPreviewTimer();
      return;
    }

    this.clearPendingTimers();
    this.open.set(true);
    this.visible.set(false);
    this.multiline.set(false);
    this.openDelayTimer = window.setTimeout(() => {
      this.openDelayTimer = null;
      if (this.open()) {
        this.multiline.set(this.shouldUseMultilineClamp());
        this.positionTimer = window.setTimeout(() => {
          this.positionTimer = null;
          if (this.open()) {
            this.updatePosition();
            this.visible.set(true);
          }
        });
      }
    }, TOOLTIP_OPEN_DELAY_MS);
  }

  hide(): void {
    this.clearPendingTimers();
    this.previewActive.set(false);
    this.open.set(false);
    this.visible.set(false);
    this.multiline.set(false);
  }

  handlePointerEnter(event: PointerEvent): void {
    if (this.hoverActive() !== null || !this.device.hasHover() || event.pointerType !== 'mouse') {
      return;
    }

    this.show();
  }

  handlePointerLeave(event: PointerEvent): void {
    if (this.hoverActive() !== null || event.pointerType !== 'mouse') {
      return;
    }

    this.hide();
  }

  @HostListener('window:scroll')
  @HostListener('window:resize')
  syncPosition(): void {
    if (!this.open()) {
      return;
    }

    this.updatePosition();
  }

  private updatePosition(): void {
    const rect = this.trigger().nativeElement.getBoundingClientRect();
    const placement = this.resolvePlacement(rect);
    const align = this.resolveAlign(rect);

    this.effectivePlacement.set(placement);
    this.effectiveAlign.set(align);
    this.position.set({
      left: rect.left + rect.width / 2,
      top: placement === 'bottom' ? rect.bottom : rect.top,
    });
  }

  private syncInitialPreview(enabled: boolean, hasText: boolean, loading: boolean): void {
    if (!enabled) {
      if (this.previewActive()) {
        this.hide();
      }
      return;
    }
    if (!hasText || loading) {
      if (this.open()) {
        this.hide();
      }
      return;
    }

    if (this.previewFinished || this.previewActive() || this.open()) {
      return;
    }

    const trigger = this.trigger().nativeElement;
    const rect = trigger.getBoundingClientRect();
    if (trigger.checkVisibility?.({ checkOpacity: true, checkVisibilityCSS: true }) === false
      || !rect.width || !rect.height || rect.bottom <= 0 || rect.top >= this.viewportHeight()
      || rect.right <= 0 || rect.left >= this.viewportWidth()) {
      this.previewFinished = true;
      return;
    }

    this.previewActive.set(true);
    this.open.set(true);
    this.positionTimer = window.setTimeout(() => {
      this.positionTimer = null;
      if (!this.open()) {
        return;
      }
      this.multiline.set(this.shouldUseMultilineClamp());
      this.updatePosition();
      this.visible.set(true);
      if (this.previewActive()) {
        this.previewTimer = window.setTimeout(() => {
          this.previewFinished = true;
          this.hide();
        }, TOOLTIP_INITIAL_PREVIEW_MS);
      }
    });
  }

  private resolvePlacement(triggerRect: DOMRect): TooltipPlacement {
    const preferredPlacement = this.placement();
    const bubbleHeight = this.bubble()?.nativeElement.getBoundingClientRect().height ?? 0;
    if (bubbleHeight <= 0) {
      return preferredPlacement;
    }

    const viewportHeight = this.viewportHeight();
    const margin = 8;
    const gap = 9;
    const hasSpaceAbove = triggerRect.top - bubbleHeight - gap >= margin;
    const hasSpaceBelow = triggerRect.bottom + bubbleHeight + gap <= viewportHeight - margin;

    if (preferredPlacement === 'top' && !hasSpaceAbove && hasSpaceBelow) {
      return 'bottom';
    }

    if (preferredPlacement === 'bottom' && !hasSpaceBelow && hasSpaceAbove) {
      return 'top';
    }

    if (!hasSpaceAbove && !hasSpaceBelow) {
      return triggerRect.top >= viewportHeight - triggerRect.bottom ? 'top' : 'bottom';
    }

    return preferredPlacement;
  }

  private resolveAlign(triggerRect: DOMRect): TooltipAlign {
    const preferredAlign = this.align();
    const bubbleWidth = this.bubble()?.nativeElement.getBoundingClientRect().width ?? 0;
    if (bubbleWidth <= 0) {
      return preferredAlign;
    }

    const viewportWidth = this.viewportWidth();
    const margin = 8;
    const center = triggerRect.left + triggerRect.width / 2;
    const candidateOrder = this.alignCandidateOrder(preferredAlign);

    return candidateOrder.reduce<{ align: TooltipAlign; overflow: number } | null>((best, align) => {
      const bounds = this.alignBounds(center, bubbleWidth, align);
      const overflow = Math.max(0, margin - bounds.left) + Math.max(0, bounds.right - (viewportWidth - margin));
      if (overflow === 0) {
        return best?.overflow === 0 ? best : { align, overflow };
      }

      if (!best || overflow < best.overflow) {
        return { align, overflow };
      }

      return best;
    }, null)?.align ?? preferredAlign;
  }

  private alignCandidateOrder(preferredAlign: TooltipAlign): TooltipAlign[] {
    if (preferredAlign === 'start') {
      return ['start', 'center', 'end'];
    }

    if (preferredAlign === 'end') {
      return ['end', 'center', 'start'];
    }

    return ['center', 'end', 'start'];
  }

  private alignBounds(center: number, width: number, align: TooltipAlign): TooltipBounds {
    const arrowOffset = 17.6;
    if (align === 'start') {
      return {
        left: center - arrowOffset,
        right: center - arrowOffset + width,
      };
    }

    if (align === 'end') {
      return {
        left: center - width + arrowOffset,
        right: center + arrowOffset,
      };
    }

    return {
      left: center - width / 2,
      right: center + width / 2,
    };
  }

  private shouldUseMultilineClamp(): boolean {
    const bubbleElement = this.bubble()?.nativeElement;
    const contentElement = bubbleElement?.querySelector<HTMLElement>('.cz-tooltip__content');
    if (!contentElement) {
      return false;
    }

    return contentElement.scrollWidth > Math.ceil(contentElement.clientWidth) + 1;
  }

  private clearPendingTimers(): void {
    this.clearPreviewTimer();
    if (this.openDelayTimer !== null) {
      window.clearTimeout(this.openDelayTimer);
      this.openDelayTimer = null;
    }

    if (this.positionTimer !== null) {
      window.clearTimeout(this.positionTimer);
      this.positionTimer = null;
    }
  }

  private clearPreviewTimer(): void {
    if (this.previewTimer !== null) {
      window.clearTimeout(this.previewTimer);
      this.previewTimer = null;
    }
  }

  private viewportWidth(): number {
    return document.documentElement.clientWidth || window.innerWidth;
  }

  private viewportHeight(): number {
    return document.documentElement.clientHeight || window.innerHeight;
  }
}
