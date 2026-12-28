import { Injectable, signal } from '@angular/core';

interface ActivePopout {
  readonly kind: GameplayPopoutKind;
  readonly restore: () => void;
}

export type GameplayPopoutKind = 'zone' | 'tokens' | 'activity';

@Injectable()
export class GameplayPopoutService {
  private readonly active = new Map<Window, ActivePopout>();
  private dismissMenu: { readonly window: Window; readonly dismiss: () => void } | null = null;
  private readonly menuSource = signal<Window | null>(null);
  readonly menuWindow = this.menuSource.asReadonly();

  restoreTransient(): void {
    for (const popout of [...this.active.values()]) {
      if (popout.kind !== 'activity') popout.restore();
    }
  }

  register(window: Window, kind: GameplayPopoutKind, restore: () => void): void {
    this.active.set(window, { kind, restore });
  }

  release(window: Window): void {
    if (!this.active.delete(window)) return;
    if (this.dismissMenu?.window === window) {
      this.dismissMenu.dismiss();
      this.dismissMenu = null;
    }
    if (this.menuSource() === window) this.menuSource.set(null);
  }

  setMenuSource(event: MouseEvent): void {
    const target = event.target as Node | null;
    const source = target?.ownerDocument?.defaultView ?? null;
    this.menuSource.set(source && this.active.has(source) ? source : null);
  }

  clearMenuSource(): void {
    this.menuSource.set(null);
  }

  registerMenuDismissal(dismiss: () => void): void {
    const window = this.menuSource();
    if (window) this.dismissMenu = { window, dismiss };
  }

  releaseMenuDismissal(dismiss: () => void): void {
    if (this.dismissMenu?.dismiss === dismiss) this.dismissMenu = null;
  }
}
