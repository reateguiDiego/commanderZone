export type ModalPopoutContext =
  | { readonly kind: 'zone'; readonly playerId: string; readonly zone: 'graveyard' | 'exile' }
  | { readonly kind: 'tokens'; readonly playerId: string; readonly search: 'token' | 'emblem' | 'dungeon' };

interface ModalPopoutSession {
  readonly name: string;
  readonly pathname: string;
  readonly context: ModalPopoutContext;
}

const STORAGE_KEY = 'cz.gameplay.modal-popout';
const WINDOW_MARKER = 'data-cz-modal-popout';

export function createModalPopoutName(): string {
  return `cz-modal-${Array.from(window.crypto.getRandomValues(new Uint32Array(4)), value => value.toString(16)).join('')}`;
}

export function rememberModalPopout(name: string, context: ModalPopoutContext, popup: Window): void {
  popup.document.documentElement.setAttribute(WINDOW_MARKER, 'true');
  try {
    window.sessionStorage.setItem(STORAGE_KEY, JSON.stringify({ name, pathname: window.location.pathname, context }));
  } catch {
    // The window remains usable without reload recovery.
  }
}

export function forgetModalPopout(name: string): void {
  try {
    if (readModalPopout()?.name === name) window.sessionStorage.removeItem(STORAGE_KEY);
  } catch {
    // Storage may be disabled.
  }
}

export function recoverModalPopout(kind?: 'zone' | 'tokens'): { session: ModalPopoutSession; popup: Window } | null {
  const session = readModalPopout();
  if (!session || session.pathname !== window.location.pathname || (kind && session.context.kind !== kind)) return null;
  let popup: Window | null = null;
  try {
    popup = window.open('', session.name);
    if (popup && !popup.closed && popup.opener === window && popup.document.documentElement.hasAttribute(WINDOW_MARKER)) {
      return { session, popup };
    }
    if (popup?.opener === window && popup.location.href === 'about:blank') popup.close();
  } catch {
    // A blocked or cross-origin window cannot be recovered.
  }
  forgetModalPopout(session.name);
  return null;
}

function readModalPopout(): ModalPopoutSession | null {
  if (typeof window === 'undefined') return null;
  try {
    const raw = window.sessionStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    const value = JSON.parse(raw) as Partial<ModalPopoutSession>;
    const context = value.context;
    if (typeof value.name !== 'string' || !value.name.startsWith('cz-modal-') || typeof value.pathname !== 'string'
      || !context || typeof context.playerId !== 'string' || !context.playerId) return null;
    if (context.kind === 'zone' && ['graveyard', 'exile'].includes(context.zone)) return value as ModalPopoutSession;
    if (context.kind === 'tokens' && ['token', 'emblem', 'dungeon'].includes(context.search)) return value as ModalPopoutSession;
  } catch {
    // Storage can be disabled or contain an obsolete entry.
  }
  return null;
}
