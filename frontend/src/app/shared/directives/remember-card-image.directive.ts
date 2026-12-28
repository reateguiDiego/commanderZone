import { AfterViewInit, Directive, ElementRef, HostListener, inject } from '@angular/core';
import { loadedImages } from '../utils/loaded-image-registry';

@Directive({ selector: 'img[appRememberCardImage]' })
export class RememberCardImageDirective implements AfterViewInit {
  private readonly image = inject<ElementRef<HTMLImageElement>>(ElementRef).nativeElement;

  ngAfterViewInit(): void {
    if (this.image.complete && this.image.naturalWidth > 0) this.remember();
  }

  @HostListener('load')
  remember(): void {
    loadedImages.remember(this.image.currentSrc || this.image.src);
  }

  @HostListener('error')
  forget(): void {
    loadedImages.forget(this.image.currentSrc || this.image.src);
  }
}
