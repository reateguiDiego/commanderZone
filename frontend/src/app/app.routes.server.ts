import { RenderMode, ServerRoute } from '@angular/ssr';
import { LEGAL_PRERENDER_ROUTES } from './core/legal/legal-routes';
import { SEO_PRERENDER_ROUTES, toAngularServerRoutePath } from './core/localization/seo-prerender-routes';

const seoServerRoutes: ServerRoute[] = SEO_PRERENDER_ROUTES.map((path): ServerRoute => ({
  path: toAngularServerRoutePath(path),
  renderMode: RenderMode.Prerender,
}));
const legalServerRoutes: ServerRoute[] = LEGAL_PRERENDER_ROUTES.map((path): ServerRoute => ({
  path: toAngularServerRoutePath(path),
  renderMode: RenderMode.Prerender,
}));

export const serverRoutes: ServerRoute[] = [
  ...seoServerRoutes,
  ...legalServerRoutes,
  { path: 'contact', renderMode: RenderMode.Client },
  { path: 'auth/login', renderMode: RenderMode.Client },
  { path: 'auth/register', renderMode: RenderMode.Client },
  { path: 'auth/password-reset', renderMode: RenderMode.Client },
  { path: 'email-verification', renderMode: RenderMode.Client },
  { path: 'games/:id/debug', renderMode: RenderMode.Client },
  { path: 'games/:id', renderMode: RenderMode.Client },
  { path: 'playtest', renderMode: RenderMode.Client },
  { path: 'playtest/:id', renderMode: RenderMode.Client },
  { path: 'admin', renderMode: RenderMode.Client },
  { path: 'dashboard', renderMode: RenderMode.Client },
  { path: 'cards', renderMode: RenderMode.Client },
  { path: 'community', renderMode: RenderMode.Client },
  { path: 'community/precons', renderMode: RenderMode.Client },
  { path: 'community/precons/:id', renderMode: RenderMode.Client },
  { path: 'community/decks', renderMode: RenderMode.Client },
  { path: 'community/decks/:slug/analysis', renderMode: RenderMode.Client },
  { path: 'community/decks/:id', renderMode: RenderMode.Client },
  { path: 'community/top-commanders', renderMode: RenderMode.Client },
  { path: 'community/top-cards', renderMode: RenderMode.Client },
  { path: 'community/users/:username', renderMode: RenderMode.Client },
  { path: 'community/commanders/:slug', renderMode: RenderMode.Client },
  { path: 'community/cards/:slug', renderMode: RenderMode.Client },
  { path: 'decks', renderMode: RenderMode.Client },
  { path: 'decks/:slug/analysis', renderMode: RenderMode.Client },
  { path: 'decks/:slug', renderMode: RenderMode.Client },
  { path: 'rooms', renderMode: RenderMode.Client },
  { path: 'rooms/:id/waiting', renderMode: RenderMode.Client },
  { path: 'table-assistant', renderMode: RenderMode.Client },
  { path: 'table-assistant/:id', renderMode: RenderMode.Client },
  { path: 'room/:id', renderMode: RenderMode.Client },
  { path: 'welcome', renderMode: RenderMode.Client },
  { path: '**', renderMode: RenderMode.Server, status: 404 },
];
