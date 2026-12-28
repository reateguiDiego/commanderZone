import { preloadImage } from './image-preload';
import { loadedImages, LoadedImageRegistry } from './loaded-image-registry';

describe('loaded image registry', () => {
  it('preserves image variants and normalizes relative URLs and fragments', () => {
    const registry = new LoadedImageRegistry();
    registry.remember('/cards/one.jpg?version=1#preview');
    expect(registry.has(new URL('/cards/one.jpg?version=1', document.baseURI).href)).toBe(true);
    expect(registry.has('/cards/one.jpg?version=2')).toBe(false);
    registry.forget('/cards/one.jpg?version=1');
    expect(registry.has('/cards/one.jpg?version=1')).toBe(false);
    registry.remember('data:image/png;base64,abc');
    expect(registry.has('data:image/png;base64,abc')).toBe(false);
  });

  it('expires entries and evicts the least recently used URLs', () => {
    vi.useFakeTimers();
    try {
      const registry = new LoadedImageRegistry();
      for (let index = 0; index < 1024; index++) registry.remember(`/cards/${index}.jpg`);
      expect(registry.has('/cards/0.jpg')).toBe(true);
      registry.remember('/cards/new.jpg');
      expect(registry.has('/cards/1.jpg')).toBe(false);
      expect(registry.has('/cards/0.jpg')).toBe(true);
      vi.advanceTimersByTime(31 * 60 * 1000);
      expect(registry.has('/cards/0.jpg')).toBe(false);
    } finally {
      vi.useRealTimers();
    }
  });

  it('does not start another preload for an image already loaded by a view', async () => {
    const url = 'https://cards.example.test/already-loaded.jpg';
    loadedImages.remember(url);
    const image = vi.spyOn(globalThis, 'Image');
    try {
      expect(await preloadImage(url, { reuseLoaded: true })).toBe(true);
      expect(image).not.toHaveBeenCalled();
    } finally {
      image.mockRestore();
    }
  });
});
