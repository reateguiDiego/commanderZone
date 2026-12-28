interface ActivityPopoutSession {
  readonly name: string;
  readonly pathname: string;
}

const STORAGE_KEY = 'cz.gameplay.activity-popout';
const WINDOW_MARKER = 'data-cz-activity-popout';

export function createActivityPopoutName(): string {
  const values = window.crypto.getRandomValues(new Uint32Array(4));
  return `cz-activity-${Array.from(values, (value) => value.toString(16)).join('')}`;
}

export function rememberActivityPopout(name: string): void {
  try {
    window.sessionStorage.setItem(STORAGE_KEY, JSON.stringify({ name, pathname: window.location.pathname }));
  } catch {
    // The popup still works when browser storage is unavailable.
  }
}

export function forgetActivityPopout(name: string): void {
  try {
    if (readSession()?.name === name) window.sessionStorage.removeItem(STORAGE_KEY);
  } catch {
    // Storage may be disabled.
  }
}

export function markActivityPopout(popup: Window): void {
  popup.document.documentElement.setAttribute(WINDOW_MARKER, 'true');
}

/** Reuses only the popup belonging to this tab and this game. */
export function recoverActivityPopout(): Window | null {
  const session = readSession();
  if (!session || session.pathname !== window.location.pathname) return null;

  let popup: Window | null = null;
  try {
    popup = window.open('', session.name);
    if (!popup || popup.closed) return null;
    if (popup.opener === window && popup.document.documentElement.hasAttribute(WINDOW_MARKER)) {
      return popup;
    }
    // A missing named window can create a fresh blank window in permissive browsers.
    if (popup.opener === window && popup.location.href === 'about:blank') popup.close();
  } catch {
    // Cross-origin or blocked windows cannot be recovered safely.
  }
  return null;
}

function readSession(): ActivityPopoutSession | null {
  try {
    const raw = window.sessionStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    const value: unknown = JSON.parse(raw);
    if (typeof value !== 'object' || value === null || !('name' in value) || !('pathname' in value)) return null;
    if (typeof value.name !== 'string' || typeof value.pathname !== 'string') return null;
    if (!value.name.startsWith('cz-activity-')) return null;
    return { name: value.name, pathname: value.pathname };
  } catch {
    return null;
  }
}
