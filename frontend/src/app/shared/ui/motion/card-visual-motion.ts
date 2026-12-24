import { gsap } from 'gsap';

export const CARD_EXPANDED_SCALE = 1.25;

export interface CardVisualPosition {
  readonly x: number;
  readonly y: number;
  readonly scale: number;
}

export function animateCardVisual(visual: HTMLElement, position: CardVisualPosition, reducedMotion: boolean): void {
  gsap.to(visual, {
    ...position,
    duration: reducedMotion ? 0 : position.scale > 1 ? 0.42 : 0.48,
    ease: 'power3.out',
    overwrite: 'auto',
    force3D: true,
  });
}

export function clearCardVisuals(visuals: ArrayLike<HTMLElement>): void {
  if (visuals.length === 0) return;
  gsap.killTweensOf(Array.from(visuals));
  gsap.set(Array.from(visuals), { clearProps: 'transform' });
}
