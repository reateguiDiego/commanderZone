import { DOCUMENT } from '@angular/common';
import { DestroyRef, Directive, ElementRef, inject, input } from '@angular/core';
import type { ManaSourceColor } from '../../../utils/deck-mana-source-profiles';
import { DECK_ANALYSIS_STORE } from '../deck-analysis-store.token';

type AnalysisTooltipTrigger =
  | { readonly kind: 'metric'; readonly title: string; readonly items: readonly string[] }
  | { readonly kind: 'curve'; readonly value: number }
  | { readonly kind: 'source'; readonly color: ManaSourceColor; readonly title: string };

@Directive({
  selector: '[analysisTooltip]',
  host: {
    '(pointerenter)': 'onPointerEnter($event)',
    '(pointermove)': 'onPointerMove($event)',
    '(pointerleave)': 'onPointerLeave($event)',
    '(click)': 'togglePinned()',
    '(focus)': 'onFocus()',
    '(blur)': 'onBlur()',
    '[attr.aria-expanded]': 'isPinned()',
  },
})
export class AnalysisTooltipTriggerDirective {
  readonly trigger = input.required<AnalysisTooltipTrigger>({ alias: 'analysisTooltip' });
  private readonly store = inject(DECK_ANALYSIS_STORE);
  private readonly host = inject<ElementRef<Element>>(ElementRef).nativeElement;
  private readonly document = inject(DOCUMENT);
  private readonly owner = Symbol('analysis tooltip');
  private stopListening: (() => void) | null = null;

  constructor() {
    inject(DestroyRef).onDestroy(() => {
      this.stopListening?.();
      if (this.isPinned()) this.store.hideHoverList();
    });
  }

  isPinned(): boolean {
    return this.store.hoverList()?.pinnedBy === this.owner;
  }

  onPointerEnter(event: PointerEvent): void {
    if (event.pointerType === 'mouse' && !this.store.hoverList()?.pinnedBy) {
      this.show(event);
    }
  }

  onPointerMove(event: PointerEvent): void {
    if (event.pointerType === 'mouse') this.store.moveHoverList(event);
  }

  onPointerLeave(event: PointerEvent): void {
    if (event.pointerType === 'mouse') this.store.scheduleHideHoverList();
  }

  onFocus(): void {
    if (this.host.matches(':focus-visible') && !this.store.hoverList()?.pinnedBy) {
      this.showAtHost();
    }
  }

  onBlur(): void {
    this.store.scheduleHideHoverList();
  }

  togglePinned(): void {
    if (this.isPinned()) {
      this.store.hideHoverList();
      this.stopListening?.();
      return;
    }

    this.showAtHost();
    this.store.pinHoverList(this.owner);
    this.stopListening?.();
    const onOutside = (event: PointerEvent) => {
      if (!this.isPinned()) {
        this.stopListening?.();
        return;
      }
      const target = event.target;
      if (target instanceof Element && (this.host.contains(target) || target.closest('app-deck-analysis-tooltip'))) return;
      this.store.hideHoverList();
      this.stopListening?.();
    };
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && this.isPinned()) {
        this.store.hideHoverList();
        this.stopListening?.();
      }
    };
    const onScroll = (event: Event) => {
      if (event.target instanceof Element && event.target.closest('app-deck-analysis-tooltip')) return;
      if (this.isPinned()) this.store.hideHoverList();
      this.stopListening?.();
    };
    this.document.addEventListener('pointerdown', onOutside, true);
    this.document.addEventListener('keydown', onKey, true);
    this.document.addEventListener('scroll', onScroll, { capture: true, passive: true });
    this.stopListening = () => {
      this.document.removeEventListener('pointerdown', onOutside, true);
      this.document.removeEventListener('keydown', onKey, true);
      this.document.removeEventListener('scroll', onScroll, true);
      this.stopListening = null;
    };
  }

  private showAtHost(): void {
    const bounds = this.host.getBoundingClientRect();
    this.show({ clientX: bounds.left + bounds.width / 2, clientY: bounds.top + bounds.height / 2 });
  }

  private show(position: Pick<MouseEvent, 'clientX' | 'clientY'>): void {
    const trigger = this.trigger();
    switch (trigger.kind) {
      case 'metric':
        this.store.showHoverList(position, trigger.title, trigger.items);
        break;
      case 'curve':
        this.store.showCurveHoverList(position, trigger.value);
        break;
      case 'source':
        this.store.showHoverList(position, trigger.title, this.store.manaSourceCards(trigger.color), trigger.color);
        break;
    }
  }
}
