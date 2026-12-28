/** Copies presentation styles into the same-origin blank window without bootstrapping another app. */
export function prepareGameplayPopout(target: Window, source: HTMLElement, layout: 'workspace' | 'modal'): () => void {
  const document = target.document;
  const original = source.ownerDocument;
  document.title = original.title;
  const base = document.createElement('base');
  base.href = original.baseURI;
  document.head.appendChild(base);
  document.body.classList.add('gameplay-popout-window');
  if (layout === 'modal') document.body.classList.add('gameplay-popout-window--modal');

  const styles = new Map<Element, Element>();
  const syncStyles = (): void => {
    const current = new Set(original.head.querySelectorAll('style, link[rel="stylesheet"]'));
    for (const [element, copy] of styles) {
      if (!current.has(element)) {
        copy.remove();
        styles.delete(element);
      }
    }
    for (const element of current) {
      const previous = styles.get(element);
      if (previous && element.tagName !== 'STYLE') continue;
      if (previous && previous.textContent === element.textContent) continue;
      const copy = document.importNode(element, true) as HTMLElement;
      if (element instanceof HTMLElement && element.nonce) copy.nonce = element.nonce;
      if (previous) previous.replaceWith(copy);
      else document.head.appendChild(copy);
      styles.set(element, copy);
    }
  };
  syncStyles();

  const computed = original.defaultView?.getComputedStyle(source);
  if (computed) {
    for (const property of Array.from(computed)) {
      if (property.startsWith('--')) document.body.style.setProperty(property, computed.getPropertyValue(property));
    }
    document.body.style.fontFamily = computed.fontFamily;
    document.body.style.color = computed.color;
  }

  const observer = new MutationObserver(syncStyles);
  observer.observe(original.head, { childList: true, subtree: true, characterData: true });
  return () => observer.disconnect();
}
