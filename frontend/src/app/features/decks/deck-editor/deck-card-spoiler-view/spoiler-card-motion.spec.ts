import { vi } from 'vitest';
import { gsap } from 'gsap';
import { SpoilerCardMotion } from './spoiler-card-motion';

describe('SpoilerCardMotion', () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    vi.clearAllMocks();
  });

  it('debounces hover and makes room for adjacent cards', () => {
    vi.useFakeTimers();
    vi.stubGlobal('matchMedia', vi.fn(() => ({ matches: true })));
    vi.spyOn(document.documentElement, 'clientWidth', 'get').mockReturnValue(1200);
    const root = document.createElement('div');
    const grid = document.createElement('div');
    grid.className = 'spoiler-card-grid';
    root.append(grid);
    const cards = [100, 280].map((left) => {
      const card = document.createElement('article');
      card.setAttribute('data-spoiler-motion', '');
      const visual = document.createElement('div');
      visual.className = 'spoiler-card-visual';
      card.append(visual);
      grid.append(card);
      vi.spyOn(card, 'getBoundingClientRect').mockReturnValue({
        left, right: left + 160, top: 100, bottom: 320, width: 160, height: 220,
      } as DOMRect);
      return card;
    });
    const motion = new SpoilerCardMotion(root, () => true);
    cards[0].dispatchEvent(Object.assign(new MouseEvent('pointermove', {
      bubbles: true, clientX: 180, clientY: 180,
    }), { pointerType: 'mouse' }));
    vi.advanceTimersByTime(99);
    expect(cards[0].classList.contains('spoiler-card--motion-active')).toBe(false);
    vi.advanceTimersByTime(1);
    expect(cards[0].classList.contains('spoiler-card--motion-active')).toBe(true);
    expect(gsap.getProperty(cards[0].firstElementChild, 'scaleX')).toBe(1.25);
    expect(gsap.getProperty(cards[1].firstElementChild, 'x')).toBe(20);
    motion.destroy();
    expect(cards[0].classList.contains('spoiler-card--motion-active')).toBe(false);
  });

  it('cancels a pending hover when the pointer leaves', () => {
    vi.useFakeTimers();
    const root = document.createElement('div');
    const card = document.createElement('article');
    card.setAttribute('data-spoiler-motion', '');
    root.append(card);
    const motion = new SpoilerCardMotion(root, () => true);
    card.dispatchEvent(Object.assign(new MouseEvent('pointermove', { bubbles: true }), { pointerType: 'mouse' }));
    root.dispatchEvent(Object.assign(new MouseEvent('pointerleave'), { pointerType: 'mouse' }));
    vi.advanceTimersByTime(100);
    expect(card.classList.contains('spoiler-card--motion-active')).toBe(false);
    motion.destroy();
  });

  it('moves side cards across sections even when their top edges and shapes differ', () => {
    vi.useFakeTimers();
    vi.stubGlobal('matchMedia', vi.fn(() => ({ matches: true })));
    vi.spyOn(document.documentElement, 'clientWidth', 'get').mockReturnValue(1200);
    const root = document.createElement('div');
    const cards = [
      { left: 110, top: 140, width: 160, height: 220 },
      { left: 300, top: 100, width: 160, height: 220 },
      { left: 490, top: 125, width: 220, height: 150 },
    ].map(({ left, top, width, height }) => {
      const section = document.createElement('section');
      const card = document.createElement('article');
      card.setAttribute('data-spoiler-motion', '');
      const visual = document.createElement('div');
      visual.className = 'spoiler-card-visual';
      card.append(visual);
      section.append(card);
      root.append(section);
      vi.spyOn(card, 'getBoundingClientRect').mockReturnValue({
        left, top, width, height, right: left + width, bottom: top + height,
      } as DOMRect);
      return card;
    });
    const motion = new SpoilerCardMotion(root, () => true);
    cards[1].dispatchEvent(Object.assign(new MouseEvent('pointermove', {
      bubbles: true, clientX: 380, clientY: 180,
    }), { pointerType: 'mouse' }));
    vi.advanceTimersByTime(100);
    expect(gsap.getProperty(cards[0].firstElementChild, 'x')).toBe(-20);
    expect(gsap.getProperty(cards[2].firstElementChild, 'x')).toBe(20);
    motion.destroy();
  });

  it('moves the nearest card fully and only pushes further cards to avoid overlap', () => {
    vi.useFakeTimers();
    vi.stubGlobal('matchMedia', vi.fn(() => ({ matches: true })));
    vi.spyOn(document.documentElement, 'clientWidth', 'get').mockReturnValue(1200);
    const root = document.createElement('div');
    const cards = [100, 274, 448, 622].map((left) => {
      const card = document.createElement('article');
      card.setAttribute('data-spoiler-motion', '');
      const visual = document.createElement('div');
      visual.className = 'spoiler-card-visual';
      card.append(visual);
      root.append(card);
      vi.spyOn(card, 'getBoundingClientRect').mockReturnValue({
        left, right: left + 160, top: 100, bottom: 320, width: 160, height: 220,
      } as DOMRect);
      return card;
    });
    const motion = new SpoilerCardMotion(root, () => true);
    cards[1].dispatchEvent(Object.assign(new MouseEvent('pointermove', {
      bubbles: true, clientX: 350, clientY: 180,
    }), { pointerType: 'mouse' }));
    vi.advanceTimersByTime(100);
    expect(gsap.getProperty(cards[0].firstElementChild, 'x')).toBe(-20);
    expect(gsap.getProperty(cards[2].firstElementChild, 'x')).toBe(20);
    expect(gsap.getProperty(cards[3].firstElementChild, 'x')).toBe(10);
    motion.destroy();
  });
});
