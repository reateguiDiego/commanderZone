import { DOCUMENT } from '@angular/common';
import { Inject, Injectable } from '@angular/core';

interface ScrollLockSnapshot {
  readonly htmlOverflow: string;
  readonly bodyOverflow: string;
  readonly bodyPaddingRight: string;
  readonly scrollX: number;
  readonly scrollY: number;
}

@Injectable({ providedIn: 'root' })
export class BodyScrollLockService {
  private lockCount = 0;
  private snapshot: ScrollLockSnapshot | null = null;

  constructor(@Inject(DOCUMENT) private readonly documentRef: Document) {}

  lock(): void {
    if (this.lockCount === 0) {
      this.applyLock();
    }

    this.lockCount += 1;
  }

  unlock(): void {
    if (this.lockCount === 0) {
      return;
    }

    this.lockCount -= 1;
    if (this.lockCount === 0) {
      this.restoreLock();
    }
  }

  private applyLock(): void {
    const body = this.documentRef.body;
    const html = this.documentRef.documentElement;
    const scrollX = this.documentRef.defaultView?.scrollX ?? 0;
    const scrollY = this.documentRef.defaultView?.scrollY ?? 0;
    const scrollbarWidth = this.getScrollbarWidth(html);

    this.snapshot = {
      htmlOverflow: html.style.overflow,
      bodyOverflow: body.style.overflow,
      bodyPaddingRight: body.style.paddingRight,
      scrollX,
      scrollY,
    };

    if (scrollbarWidth > 0) {
      body.style.paddingRight = `${this.getBodyPaddingRight(body) + scrollbarWidth}px`;
    }

    html.style.overflow = 'hidden';
    body.style.overflow = 'hidden';
  }

  private restoreLock(): void {
    if (!this.snapshot) {
      return;
    }

    const body = this.documentRef.body;
    const html = this.documentRef.documentElement;
    const { scrollX, scrollY } = this.snapshot;

    html.style.overflow = this.snapshot.htmlOverflow;
    body.style.overflow = this.snapshot.bodyOverflow;
    body.style.paddingRight = this.snapshot.bodyPaddingRight;
    const view = this.documentRef.defaultView;
    if (view && (view.scrollX !== scrollX || view.scrollY !== scrollY)) {
      view.scrollTo({ left: scrollX, top: scrollY, behavior: 'instant' });
    }
    this.snapshot = null;
  }

  private getScrollbarWidth(html: HTMLElement): number {
    const view = this.documentRef.defaultView;
    // A stable root gutter already reserves scrollbar space while overflow is hidden.
    if (view?.getComputedStyle(html).scrollbarGutter?.includes('stable')) {
      return 0;
    }

    const viewportWidth = view?.innerWidth ?? html.clientWidth;

    // DOM test environments do not lay out the root element and report a
    // zero client width. That is not a scrollbar, so compensating with the
    // complete viewport width would leave a visible inline style behind.
    if (html.clientWidth <= 0) {
      return 0;
    }

    return Math.max(0, viewportWidth - html.clientWidth);
  }

  private getBodyPaddingRight(body: HTMLElement): number {
    const paddingRight =
      this.documentRef.defaultView?.getComputedStyle(body).paddingRight ?? body.style.paddingRight;
    const parsedPadding = Number.parseFloat(paddingRight);

    return Number.isFinite(parsedPadding) ? parsedPadding : 0;
  }
}
