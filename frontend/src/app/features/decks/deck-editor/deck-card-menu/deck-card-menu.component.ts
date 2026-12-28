import { RuntimeTranslatePipe } from '../../../../core/localization/runtime-translate.pipe';
import { TranslationService } from '../../../../core/localization/translation.service';
import { afterRenderEffect, ChangeDetectionStrategy, Component, computed, ElementRef, inject, input, signal, viewChild } from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';
import { DeckCard } from '../../../../core/models/deck.model';
import { GameChangerIconComponent } from '../../../../shared/ui/game-changer-icon/game-changer-icon.component';
import { PrettyScrollDirective } from '../../../../shared/ui/pretty-scroll/pretty-scroll.directive';
import { DeckEditorStore } from '../../data-access/deck-editor.store';
import { CardFaceImageComponent } from '../../../../shared/components/card-face-image/card-face-image.component';
import { copySummaryTranslationKey, COPY_SUMMARY_SECTIONS } from './deck-card-copy-summary';

@Component({
  selector: 'app-deck-card-menu',
  imports: [RuntimeTranslatePipe, LucideAngularModule, GameChangerIconComponent, PrettyScrollDirective, CardFaceImageComponent],
  templateUrl: './deck-card-menu.component.html',
  styleUrl: './deck-card-menu.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckCardMenuComponent {
  readonly entry = input.required<DeckCard>();
  readonly store = inject(DeckEditorStore);
  private readonly translations = inject(TranslationService);
  readonly sectionKeys = COPY_SUMMARY_SECTIONS;

  copySummaryKey(quantity: number): string {
    return copySummaryTranslationKey(quantity, this.translations.currentLocale());
  }

  updateQuantity(event: Event): void {
    const input = event.target;
    if (!(input instanceof HTMLInputElement)) return;
    const digits = input.value.replace(/\D/g, '').slice(0, 2);
    input.value = digits ? String(Math.max(1, Number(digits))) : '';
    if (input.value) this.store.setCardMenuAmount(Number(input.value));
  }

  finishQuantity(event: Event): void {
    const input = event.target;
    if (input instanceof HTMLInputElement && !input.value) {
      input.value = '1';
      this.store.setCardMenuAmount(1);
    }
  }

  private readonly popover = viewChild<ElementRef<HTMLElement>>('popover');
  private readonly bounds = signal<{ width: number; height: number; viewportWidth: number; viewportHeight: number } | null>(null);

  readonly position = computed(() => {
    const menu = this.store.cardMenu();
    const bounds = this.bounds();
    if (!menu || !bounds) return { top: menu?.top ?? 0, left: menu?.left ?? 0 };

    const margin = 12;
    return {
      top: Math.max(margin, Math.min(menu.top, bounds.viewportHeight - bounds.height - margin)),
      left: Math.max(margin, Math.min(menu.left, bounds.viewportWidth - bounds.width - margin)),
    };
  });

  constructor() {
    afterRenderEffect((onCleanup) => {
      const element = this.popover()?.nativeElement;
      const viewport = element?.ownerDocument.defaultView;
      if (!element || !viewport) return;

      const measure = () => {
        this.bounds.set({
          width: element.offsetWidth,
          height: element.offsetHeight,
          viewportWidth: viewport.innerWidth,
          viewportHeight: viewport.innerHeight,
        });
      };
      measure();
      const observer = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(measure);
      observer?.observe(element);
      viewport.addEventListener('resize', measure);
      onCleanup(() => {
        observer?.disconnect();
        viewport.removeEventListener('resize', measure);
      });
    });
  }
}
