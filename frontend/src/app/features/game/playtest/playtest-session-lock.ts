export type PlaytestLockResult = 'acquired' | 'busy' | 'unavailable';

/** Holds an exclusive browser lock while this tab edits a saved playtest. */
export class PlaytestSessionLock {
  private key: string | null = null;
  private releaseLock: (() => void) | null = null;
  private generation = 0;

  acquire(userId: string, sessionId: string): Promise<PlaytestLockResult> {
    const key = `cz.playtest.${encodeURIComponent(userId)}.${encodeURIComponent(sessionId)}`;
    if (this.key === key && this.releaseLock) return Promise.resolve('acquired');
    this.release();
    const generation = this.generation;
    if (typeof navigator === 'undefined' || !navigator.locks) return Promise.resolve('unavailable');

    return new Promise(resolve => {
      try {
        void navigator.locks.request(key, { ifAvailable: true }, lock => {
          if (!lock || generation !== this.generation) {
            resolve('busy');
            return;
          }
          this.key = key;
          return new Promise<void>(release => {
            this.releaseLock = release;
            resolve('acquired');
          });
        }).catch(() => resolve('unavailable'));
      } catch {
        resolve('unavailable');
      }
    });
  }

  release(): void {
    this.generation++;
    this.releaseLock?.();
    this.releaseLock = null;
    this.key = null;
  }
}
