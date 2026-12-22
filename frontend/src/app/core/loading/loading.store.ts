import { Injectable, computed, signal } from '@angular/core';

@Injectable({ providedIn: 'root' })
export class LoadingStore {
  private readonly pendingRequests = signal(0);
  private readonly blockingOperations = signal(0);
  private readonly overlayVisible = signal(false);

  readonly requestsActive = computed(() => this.pendingRequests() > 0);
  readonly blocking = computed(() => this.blockingOperations() > 0);
  readonly active = computed(() => this.requestsActive() || this.blocking());
  readonly globalOverlayVisible = this.overlayVisible.asReadonly();

  setGlobalOverlayVisible(visible: boolean): void {
    this.overlayVisible.set(visible);
  }

  startBlocking(): void {
    this.blockingOperations.update((count) => count + 1);
  }

  stopBlocking(): void {
    this.blockingOperations.update((count) => Math.max(0, count - 1));
  }

  start(): void {
    this.pendingRequests.update((count) => count + 1);
  }

  stop(): void {
    this.pendingRequests.update((count) => Math.max(0, count - 1));
  }
}
