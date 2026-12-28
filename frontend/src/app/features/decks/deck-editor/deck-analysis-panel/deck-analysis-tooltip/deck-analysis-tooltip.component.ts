import { DOCUMENT, NgTemplateOutlet } from '@angular/common';
import {
  ChangeDetectionStrategy, Component, DestroyRef, ElementRef, afterNextRender, afterRenderEffect, computed, inject, input, output, signal, untracked, viewChild,
} from '@angular/core';
import { RuntimeTranslatePipe } from '../../../../../core/localization/runtime-translate.pipe';
import { ManaSymbolsComponent } from '../../../../../shared/mana/mana-symbols/mana-symbols.component';
import { CzButtonDirective } from '../../../../../shared/ui/button/button.directive';
import { CloseButtonComponent } from '../../../../../shared/ui/close-button/close-button.component';
import { PrettyScrollDirective } from '../../../../../shared/ui/pretty-scroll/pretty-scroll.directive';
import { HoverListState } from '../../../models/deck-editor.models';
import { analysisTooltipLayout, analysisTooltipPosition, TooltipViewport } from './analysis-tooltip-layout';

type TooltipContent = Pick<HoverListState, 'title' | 'items' | 'sections' | 'manaSymbol' | 'pinnedBy'>;

interface TooltipMeasurement {
  readonly content: TooltipContent;
  readonly viewport: TooltipViewport;
  readonly bodyHeight: number;
  readonly width: number;
  readonly height: number;
}

@Component({
  selector: 'app-deck-analysis-tooltip',
  imports: [NgTemplateOutlet, RuntimeTranslatePipe, ManaSymbolsComponent, CzButtonDirective, CloseButtonComponent],
  hostDirectives: [PrettyScrollDirective],
  templateUrl: './deck-analysis-tooltip.component.html',
  styleUrl: './deck-analysis-tooltip.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    class: 'analysis-hover-list',
    '[style.left.px]': 'position().left',
    '[style.top.px]': 'position().top',
    '[style.width.px]': 'layout().width',
    '[class.is-positioned]': 'isPositioned()',
    '(pointerenter)': 'onPointerEnter($event)',
    '(pointerleave)': 'onPointerLeave($event)',
    '(focusin)': 'entered.emit()',
    '(focusout)': 'left.emit()',
    '(keydown.escape)': 'dismissed.emit()',
    '(window:resize)': 'updateViewport()',
  },
})
export class DeckAnalysisTooltipComponent {
  readonly hover = input.required<HoverListState>();
  readonly entered = output<void>();
  readonly left = output<void>();
  readonly dismissed = output<void>();
  private readonly view = inject(DOCUMENT).defaultView;
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly measure = viewChild.required<ElementRef<HTMLElement>>('measure');
  private readonly viewport = signal<TooltipViewport>(this.readViewport());
  // Pointer movement keeps the same content references and does not invalidate measurement.
  private readonly content = computed<TooltipContent>(() => {
    const { title, items, sections, manaSymbol, pinnedBy } = this.hover();
    return { title, items, sections, manaSymbol, pinnedBy };
  }, {
    equal: (a, b) => a.title === b.title && a.items === b.items && a.sections === b.sections
      && a.manaSymbol === b.manaSymbol && a.pinnedBy === b.pinnedBy,
  });
  private readonly measured = signal<TooltipMeasurement | null>(null);
  readonly layout = computed(() => analysisTooltipLayout(
    this.viewport(), this.measured()?.bodyHeight ?? 0, !!this.hover().pinnedBy,
  ));
  readonly isPositioned = computed(() => {
    const measurement = this.measured();
    return !!measurement
      && measurement.content === this.content()
      && measurement.viewport === this.viewport()
      && measurement.width === this.layout().width;
  });
  readonly position = computed(() => {
    const hover = this.hover();
    const layout = this.layout();
    const position = analysisTooltipPosition(this.viewport(), { x: hover.pointerX, y: hover.pointerY }, {
      width: layout.width,
      height: this.measured()?.height ?? 0,
    });
    return hover.pinnedBy && this.viewport().width <= 720
      ? { ...position, left: (this.viewport().width - layout.width) / 2 }
      : position;
  });

  constructor() {
    let observer: ResizeObserver | null = null;
    afterRenderEffect({
      read: () => {
        const content = this.content();
        const viewport = this.viewport();
        // Read after the current column count and width have been rendered.
        this.layout();
        this.measureContent(content, viewport);
      },
    });
    afterNextRender(() => {
      if (typeof ResizeObserver !== 'undefined') {
        observer = new ResizeObserver(() => {
          const content = this.content();
          if (untracked(this.measured)?.content === content) {
            this.measureContent(content, this.viewport());
          }
        });
        observer.observe(this.measure().nativeElement);
        observer.observe(this.host.nativeElement);
      }
    });
    inject(DestroyRef).onDestroy(() => observer?.disconnect());
  }

  updateViewport(): void {
    this.viewport.set(this.readViewport());
  }

  onPointerEnter(event: PointerEvent): void {
    if (event.pointerType === 'mouse') this.entered.emit();
  }

  onPointerLeave(event: PointerEvent): void {
    if (event.pointerType === 'mouse') this.left.emit();
  }

  private readViewport(): TooltipViewport {
    return { width: this.view?.innerWidth ?? 1024, height: this.view?.innerHeight ?? 768 };
  }

  private measureContent(content: TooltipContent, viewport: TooltipViewport): void {
    const bodyHeight = Math.ceil(this.measure().nativeElement.getBoundingClientRect().height);
    const bounds = this.host.nativeElement.getBoundingClientRect();
    const width = Math.round(bounds.width);
    const height = Math.ceil(bounds.height);
    const current = untracked(this.measured);
    if (!current || content !== current.content || viewport !== current.viewport
      || bodyHeight !== current.bodyHeight || width !== current.width || height !== current.height) {
      this.measured.set({ content, viewport, bodyHeight, width, height });
    }
  }
}
