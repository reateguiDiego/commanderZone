import { animateCardVisual, CARD_EXPANDED_SCALE, clearCardVisuals } from '../../../../../shared/ui/motion/card-visual-motion';

export function animateOpeningHand(list: HTMLElement, activeId: string | null, reducedMotion: boolean): void {
  for (const row of list.querySelectorAll<HTMLElement>('.opening-hand-row')) {
    const cards = Array.from(row.querySelectorAll<HTMLButtonElement>('.opening-hand-card'));
    const activeIndex = cards.findIndex((card) => card.dataset['cardId'] === activeId);
    const space = activeIndex < 0 ? 0 : cards[activeIndex].getBoundingClientRect().width * (CARD_EXPANDED_SCALE - 1) / 2;

    cards.forEach((card, index) => {
      const visual = card.querySelector<HTMLElement>('.opening-hand-card-content');
      if (!visual) {
        return;
      }

      const selected = index === activeIndex;
      animateCardVisual(visual, {
        x: activeIndex < 0 || selected ? 0 : index < activeIndex ? -space : space,
        y: 0,
        scale: selected ? CARD_EXPANDED_SCALE : 1,
      }, reducedMotion);
    });
  }
}

export function clearOpeningHandMotion(list: HTMLElement): void {
  clearCardVisuals(list.querySelectorAll<HTMLElement>('.opening-hand-card-content'));
}
