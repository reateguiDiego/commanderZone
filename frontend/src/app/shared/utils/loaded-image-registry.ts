const MAX_LOADED_IMAGES = 1024;
const MAX_AGE_MS = 30 * 60 * 1000;

/** Tracks successful loads without retaining image bytes or DOM elements. */
export class LoadedImageRegistry {
  private readonly loaded = new Map<string, number>();

  remember(url: string | null | undefined): void {
    const key = this.key(url);
    if (!key) return;
    this.loaded.delete(key);
    this.loaded.set(key, Date.now());
    if (this.loaded.size > MAX_LOADED_IMAGES) this.loaded.delete(this.loaded.keys().next().value!);
  }

  has(url: string): boolean {
    const key = this.key(url);
    if (!key) return false;
    const time = this.loaded.get(key);
    if (time === undefined) return false;
    if (Date.now() - time > MAX_AGE_MS) {
      this.loaded.delete(key);
      return false;
    }
    this.loaded.delete(key);
    this.loaded.set(key, time);
    return true;
  }

  forget(url: string | null | undefined): void {
    const key = this.key(url);
    if (key) this.loaded.delete(key);
  }

  private key(url: string | null | undefined): string | null {
    if (!url?.trim()) return null;
    try {
      const base = typeof document === 'undefined' ? undefined : document.baseURI;
      const parsed = new URL(url.trim(), base);
      if (parsed.protocol !== 'https:' && parsed.protocol !== 'http:') return null;
      parsed.hash = '';
      return parsed.href;
    } catch {
      return null;
    }
  }
}

export const loadedImages = new LoadedImageRegistry();
