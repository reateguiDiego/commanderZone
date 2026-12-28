import { AfterViewInit, Directive, ElementRef, OnDestroy, inject, output } from '@angular/core';
import { GameplayPopoutService } from './gameplay-popout.service';

/** Places the existing card menu in the window that owns the zone. */
@Directive({ selector: '[appGameplayPopoutMenu]' })
export class GameplayPopoutMenuDirective implements AfterViewInit, OnDestroy {
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly popouts = inject(GameplayPopoutService);
  private source: Window | null = null;
  private marker: Comment | null = null;
  readonly dismissed = output<void>();

  private readonly outside = (event: MouseEvent): void => {
    if (!this.host.contains(event.target as Node | null)) this.dismissed.emit();
  };

  private readonly dismiss = (): void => {
    this.marker?.replaceWith(this.host);
    this.dismissed.emit();
  };

  ngAfterViewInit(): void {
    const source = this.popouts.menuWindow();
    if (!source || source.closed) return;
    this.source = source;
    this.marker = this.host.ownerDocument.createComment('gameplay-popout-menu');
    this.host.before(this.marker);
    source.document.body.appendChild(this.host);
    source.document.addEventListener('mousedown', this.outside, true);
    source.addEventListener('pagehide', this.dismiss);
    this.popouts.registerMenuDismissal(this.dismiss);
  }

  ngOnDestroy(): void {
    this.source?.document.removeEventListener('mousedown', this.outside, true);
    this.source?.removeEventListener('pagehide', this.dismiss);
    this.popouts.releaseMenuDismissal(this.dismiss);
    this.marker?.remove();
    if (this.source) this.popouts.clearMenuSource();
  }
}
