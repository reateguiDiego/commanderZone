import { DOCUMENT } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, computed, inject, input, output, signal } from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';
import { RuntimeTranslatePipe } from '../../../../../core/localization/runtime-translate.pipe';
import { CzButtonDirective } from '../../../../../shared/ui/button/button.directive';
import { PrettyScrollDirective } from '../../../../../shared/ui/pretty-scroll/pretty-scroll.directive';

@Component({
  selector: 'app-card-search-help',
  imports: [LucideAngularModule, RuntimeTranslatePipe, CzButtonDirective, PrettyScrollDirective],
  templateUrl: './card-search-help.component.html',
  styleUrl: './card-search-help.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CardSearchHelpComponent {
  private readonly document = inject(DOCUMENT);
  private readonly elementRef = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly destroyRef = inject(DestroyRef);

  readonly triggerVisible = input(true);
  readonly externalOpen = input<boolean | null>(null, { alias: 'open' });
  readonly openChange = output<boolean>();
  readonly internalOpen = signal(false);
  readonly open = computed(() => this.externalOpen() ?? this.internalOpen());

  constructor() {
    const closeFromOutsidePointerDown = (event: Event): void => this.closeFromOutsidePointerDown(event);
    const closeFromOutsideScroll = (event: Event): void => {
      if (this.open() && !this.containsTarget(event.target)) {
        this.setOpen(false);
      }
    };

    this.document.addEventListener('pointerdown', closeFromOutsidePointerDown, true);
    this.document.addEventListener('scroll', closeFromOutsideScroll, true);
    this.document.addEventListener('wheel', closeFromOutsideScroll, { capture: true, passive: true });
    this.destroyRef.onDestroy(() => {
      this.document.removeEventListener('pointerdown', closeFromOutsidePointerDown, true);
      this.document.removeEventListener('scroll', closeFromOutsideScroll, true);
      this.document.removeEventListener('wheel', closeFromOutsideScroll, true);
    });
  }

  toggle(): void {
    this.setOpen(!this.open());
  }

  close(): void {
    this.setOpen(false);
  }

  private containsTarget(target: EventTarget | null): boolean {
    return target instanceof Node && this.elementRef.nativeElement.contains(target);
  }

  private closeFromOutsidePointerDown(event: Event): void {
    if (!this.open()) {
      return;
    }

    const target = event.target;
    if (this.containsTarget(target)) {
      return;
    }

    if (target instanceof Element && target.closest('[data-action-id="card-search-help"]')) {
      return;
    }

    this.setOpen(false);
  }

  private setOpen(open: boolean): void {
    if (this.externalOpen() === null) {
      this.internalOpen.set(open);
    }
    this.openChange.emit(open);
  }
}
