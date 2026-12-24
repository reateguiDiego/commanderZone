import { animateCardVisual, CARD_EXPANDED_SCALE, clearCardVisuals, type CardVisualPosition } from '../../../../shared/ui/motion/card-visual-motion';

const HOVER_DELAY_MS = 100;
const CARD_SELECTOR = '[data-spoiler-motion]';
const VISUAL_SELECTOR = '.spoiler-card-visual';
const RESTING_POSITION: CardVisualPosition = { x: 0, y: 0, scale: 1 };
const MIN_NEIGHBOR_GAP = 4;

interface SideNeighbor {
  readonly visual: HTMLElement;
  readonly bounds: DOMRect;
}

export class SpoilerCardMotion {
  private active: HTMLElement | null = null;
  private activeBounds: DOMRect | null = null;
  private pending: HTMLElement | null = null;
  private timer: ReturnType<typeof setTimeout> | null = null;
  private readonly animated = new Set<HTMLElement>();
  private readonly touched = new Set<HTMLElement>();

  constructor(private readonly root: HTMLElement, private readonly canHover: () => boolean) {
    root.addEventListener('pointermove', this.onPointerMove, { passive: true });
    root.addEventListener('pointerleave', this.onPointerLeave);
    root.addEventListener('focusin', this.onFocusIn);
    root.addEventListener('focusout', this.onFocusOut);
    root.ownerDocument.addEventListener('scroll', this.onViewportChange, { capture: true, passive: true });
    root.ownerDocument.defaultView?.addEventListener('resize', this.onViewportChange);
  }

  destroy(): void {
    this.root.removeEventListener('pointermove', this.onPointerMove);
    this.root.removeEventListener('pointerleave', this.onPointerLeave);
    this.root.removeEventListener('focusin', this.onFocusIn);
    this.root.removeEventListener('focusout', this.onFocusOut);
    this.root.ownerDocument.removeEventListener('scroll', this.onViewportChange, true);
    this.root.ownerDocument.defaultView?.removeEventListener('resize', this.onViewportChange);
    this.cancelPending();
    this.active?.classList.remove('spoiler-card--motion-active');
    clearCardVisuals(Array.from(this.touched));
    this.animated.clear();
    this.touched.clear();
  }

  private readonly onPointerMove = (event: PointerEvent): void => {
    if (event.pointerType !== 'mouse' || !this.canHover()) return;
    const element = event.target instanceof Element ? event.target : null;
    const target = element?.closest<HTMLElement>(CARD_SELECTOR) ?? null;
    const card = target && this.root.contains(target) ? target : null;
    // Keep the current card while the pointer is inside its expanded footprint.
    if (this.active && this.activeBounds && this.root.contains(this.active) && (card || element?.closest('.spoiler-card-grid'))) {
      const bounds = this.activeBounds;
      const extraX = bounds.width * (CARD_EXPANDED_SCALE - 1) / 2;
      const extraY = bounds.height * (CARD_EXPANDED_SCALE - 1) / 2;
      if (event.clientX >= bounds.left - extraX && event.clientX <= bounds.right + extraX
          && event.clientY >= bounds.top - extraY && event.clientY <= bounds.bottom + extraY) {
        this.schedule(this.active);
        return;
      }
    }
    this.schedule(card);
  };

  private readonly onPointerLeave = (event: PointerEvent): void => {
    if (event.pointerType === 'mouse') this.schedule(null);
  };

  private readonly onFocusIn = (event: FocusEvent): void => {
    const target = event.target;
    if (!(target instanceof HTMLElement) || !target.matches(':focus-visible')) return;
    const card = target.closest<HTMLElement>(CARD_SELECTOR);
    if (card) {
      this.cancelPending();
      this.activate(card);
    }
  };

  private readonly onFocusOut = (event: FocusEvent): void => {
    if (this.active && !(event.relatedTarget instanceof Node && this.active.contains(event.relatedTarget))) {
      this.schedule(null);
    }
  };

  private readonly onViewportChange = (): void => {
    this.cancelPending();
    this.activate(null);
  };

  private schedule(card: HTMLElement | null): void {
    if (this.timer !== null && this.pending === card) return;
    this.cancelPending();
    if (this.active === card) return;
    this.pending = card;
    this.timer = setTimeout(() => {
      this.timer = null;
      this.activate(card && this.root.contains(card) ? card : null);
    }, HOVER_DELAY_MS);
  }

  private cancelPending(): void {
    if (this.timer !== null) clearTimeout(this.timer);
    this.timer = null;
    this.pending = null;
  }

  private activate(card: HTMLElement | null): void {
    if (this.active === card) return;
    const positions = card ? this.neighborPositions(card) : new Map<HTMLElement, CardVisualPosition>();
    this.activeBounds = card?.getBoundingClientRect() ?? null;
    this.active?.classList.remove('spoiler-card--motion-active');
    this.active = card;
    card?.classList.add('spoiler-card--motion-active');
    const reducedMotion = this.root.ownerDocument.defaultView?.matchMedia?.('(prefers-reduced-motion: reduce)').matches === true;
    for (const visual of new Set([...this.animated, ...positions.keys()])) {
      if (this.root.contains(visual)) {
        animateCardVisual(visual, positions.get(visual) ?? RESTING_POSITION, reducedMotion);
      } else {
        clearCardVisuals([visual]);
      }
    }
    this.animated.clear();
    for (const visual of this.touched) {
      if (!this.root.contains(visual)) this.touched.delete(visual);
    }
    for (const visual of positions.keys()) {
      this.animated.add(visual);
      this.touched.add(visual);
    }
  }

  private neighborPositions(card: HTMLElement): Map<HTMLElement, CardVisualPosition> {
    const positions = new Map<HTMLElement, CardVisualPosition>();
    const bounds = card.getBoundingClientRect();
    const viewportWidth = this.root.ownerDocument.documentElement.clientWidth;
    const spaceX = bounds.width * (CARD_EXPANDED_SCALE - 1) / 2;
    const spaceY = bounds.height * (CARD_EXPANDED_SCALE - 1) / 2;
    const correction = Math.max(0, spaceX - bounds.left) - Math.max(0, bounds.right + spaceX - viewportWidth);
    const left: SideNeighbor[] = [];
    const right: SideNeighbor[] = [];
    for (const neighbor of this.root.querySelectorAll<HTMLElement>(CARD_SELECTOR)) {
      if (neighbor.closest('[inert]')) continue;
      const visual = neighbor.querySelector<HTMLElement>(VISUAL_SELECTOR);
      if (!visual) continue;
      if (neighbor === card) {
        positions.set(visual, { x: correction, y: 0, scale: CARD_EXPANDED_SCALE });
        continue;
      }
      const rect = neighbor.getBoundingClientRect();
      if (rect.width <= 0 || rect.height <= 0) continue;
      const verticalOverlap = Math.max(0, Math.min(rect.bottom, bounds.bottom) - Math.max(rect.top, bounds.top));
      const sameBand = verticalOverlap >= Math.min(rect.height, bounds.height) * 0.4;
      const overlapsX = rect.right > bounds.left && rect.left < bounds.right;
      // Sections and landscape cards can share a visual row with different top edges.
      if (sameBand && !overlapsX) {
        (rect.right <= bounds.left ? left : right).push({ visual, bounds: rect });
      } else if (neighbor.parentElement === card.parentElement && overlapsX && Math.abs(rect.top - bounds.top) < bounds.height * 1.7) {
        positions.set(visual, { x: 0, y: rect.top < bounds.top ? -spaceY : spaceY, scale: 1 });
      }
    }
    this.positionSideNeighbors(positions, left, bounds, -1, spaceX - correction, viewportWidth);
    this.positionSideNeighbors(positions, right, bounds, 1, spaceX + correction, viewportWidth);
    return positions;
  }

  private positionSideNeighbors(
    positions: Map<HTMLElement, CardVisualPosition>,
    neighbors: SideNeighbor[],
    active: DOMRect,
    direction: -1 | 1,
    initialShift: number,
    viewportWidth: number,
  ): void {
    neighbors.sort((a, b) => direction < 0
      ? b.bounds.right - a.bounds.right
      : a.bounds.left - b.bounds.left);
    let previous = active;
    let shift = Math.max(0, initialShift);

    for (const neighbor of neighbors) {
      const gap = direction < 0
        ? previous.left - neighbor.bounds.right
        : neighbor.bounds.left - previous.right;
      if (previous !== active) {
        shift = Math.max(0, shift - Math.max(0, gap - MIN_NEIGHBOR_GAP));
      }
      if (shift <= 0 || gap > Math.max(48, active.width * 0.5)) break;

      const available = direction < 0 ? neighbor.bounds.left : viewportWidth - neighbor.bounds.right;
      shift = Math.min(shift, Math.max(0, available));
      positions.set(neighbor.visual, { x: direction * shift, y: 0, scale: 1 });
      previous = neighbor.bounds;
    }
  }
}
