import { inject, Injectable } from '@angular/core';
import { LoadingStore } from '../../../core/loading/loading.store';

const LOADING_DELAY_MS = 250;

/** Shows the global overlay only when opening a playtest takes noticeable time. */
@Injectable({ providedIn: 'root' })
export class PlaytestLoadingService {
  private readonly loading = inject(LoadingStore);

  track(): () => void {
    if (typeof window === 'undefined') return () => undefined;

    let blocking = false;
    let finished = false;
    const timer = setTimeout(() => {
      blocking = true;
      this.loading.startBlocking();
    }, LOADING_DELAY_MS);

    return () => {
      if (finished) return;
      finished = true;
      clearTimeout(timer);
      if (blocking) this.loading.stopBlocking();
    };
  }
}
