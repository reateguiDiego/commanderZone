import { inject } from '@angular/core';
import { Route, Routes } from '@angular/router';
import { TranslateService } from '@ngx-translate/core';
import { map } from 'rxjs';
import { runtimeTranslationFallback } from './core/localization/runtime-translate.pipe';
import { adminAccessGuard, authGuard, guestGuard } from './core/auth/auth.guard';
import { playtestSessionGuard } from './features/game/playtest/playtest-session.guard';
import { SEO_LANDING_ROUTES } from './features/seo-landings/seo-landing.routes';
import { LEGAL_ROUTES } from './features/legal/legal.routes';

const AUTHENTICATED_DASHBOARD_ROUTE_GROUP: Route = {
  path: '',
  canActivate: [authGuard],
  data: { pageKey: 'app' },
  children: [
    {
      path: 'admin',
      loadComponent: () => import('./features/admin/admin-page/admin-page.component')
        .then((component) => component.AdminPageComponent),
      canActivate: [adminAccessGuard],
      data: { pageKey: 'admin' },
      title: 'Admin | CommanderZone',
    },
    {
      path: 'dashboard',
      loadComponent: () => import('./features/dashboard/dashboard-home/dashboard-home.component')
        .then((component) => component.DashboardHomeComponent),
      data: { pageKey: 'dashboard' },
    },
    {
      path: 'cards',
      loadComponent: () => import('./features/cards/card-search/card-search.component')
        .then((component) => component.CardSearchComponent),
      data: { pageKey: 'cards' },
    },
    {
      path: 'decks',
      loadComponent: () => import('./features/decks/deck-list/deck-list.component')
        .then((component) => component.DeckListComponent),
      data: { pageKey: 'decks' },
    },
    {
      path: 'decks/:slug/analysis',
      loadComponent: () => import('./features/decks/deck-advanced-analysis/deck-advanced-analysis-page.component')
        .then((component) => component.DeckAdvancedAnalysisPageComponent),
      data: { pageKey: 'deckEditor' },
    },
    {
      path: 'decks/:slug',
      loadComponent: () => import('./features/decks/deck-editor/deck-editor.component')
        .then((component) => component.DeckEditorComponent),
      data: { pageKey: 'deckEditor' },
    },
    {
      path: 'rooms',
      loadComponent: () => import('./features/rooms/rooms/rooms.component')
        .then((component) => component.RoomsComponent),
      data: { pageKey: 'rooms' },
    },
    {
      path: 'rooms/:id/waiting',
      loadComponent: () => import('./features/rooms/waiting-room/waiting-room.component')
        .then((component) => component.WaitingRoomComponent),
      data: { pageKey: 'waitingRoom' },
    },
    {
      path: 'table-assistant',
      loadComponent: () => import('./features/table-assistant/table-assistant-page/table-assistant-page.component')
        .then((component) => component.TableAssistantPageComponent),
      data: { pageKey: 'tableAssistantApp' },
    },
    {
      path: 'table-assistant/:id',
      loadComponent: () => import('./features/table-assistant/table-assistant-room/table-assistant-room.component')
        .then((component) => component.TableAssistantRoomComponent),
      data: { pageKey: 'tableAssistantApp' },
    },
    { path: '', pathMatch: 'full', redirectTo: 'dashboard', data: { pageKey: 'dashboard' } },
  ],
};

export const routes: Routes = [
  ...SEO_LANDING_ROUTES,
  ...LEGAL_ROUTES,
  {
    path: 'contact',
    loadComponent: () => import('./features/contact/contact-page/contact-page.component')
      .then((component) => component.ContactPageComponent),
    data: { pageKey: 'contact' },
  },
  {
    path: 'welcome',
    loadComponent: () => import('./features/onboarding/onboarding-page/onboarding-page.component')
      .then((component) => component.OnboardingPageComponent),
    canActivate: [guestGuard],
    data: { pageKey: 'app' },
    title: 'CommanderZone',
  },
  {
    path: 'room/:id',
    loadComponent: () => import('./features/onboarding/demo-room-page/demo-room-page.component')
      .then((component) => component.DemoRoomPageComponent),
    data: { pageKey: 'demoRoom' },
    title: 'CommanderZone',
  },
  {
    path: '',
    loadComponent: () => import('./features/dashboard/dashboard-shell/dashboard-shell.component')
      .then((component) => component.DashboardShellComponent),
    data: { pageKey: 'publicCommunity' },
    children: [
      {
        path: 'community',
        loadComponent: () => import('./features/community/community-page/community-page.component')
          .then((component) => component.CommunityPageComponent),
        data: { pageKey: 'publicCommunity' },
        title: 'Community Commander Decks | CommanderZone',
      },
      {
        path: 'community/precons',
        loadComponent: () => import('./features/community/community-deck-list-page/community-deck-list-page.component')
          .then((component) => component.CommunityDeckListPageComponent),
        data: { pageKey: 'publicCommunity', precon: true },
        title: 'Commander Preconstructed Decks | CommanderZone',
      },
      {
        path: 'community/precons/:id',
        loadComponent: () => import('./features/community/community-deck-detail-page/community-deck-detail-page.component')
          .then((component) => component.CommunityDeckDetailPageComponent),
        data: { pageKey: 'publicCommunity', precon: true },
      },
      {
        path: 'community/decks',
        loadComponent: () => import('./features/community/community-deck-list-page/community-deck-list-page.component')
          .then((component) => component.CommunityDeckListPageComponent),
        data: { pageKey: 'publicCommunity' },
        title: 'Public Commander Decks | CommanderZone',
      },
      {
        path: 'community/decks/:slug/analysis',
        loadComponent: () => import('./features/community/community-deck-advanced-analysis-page/community-deck-advanced-analysis-page.component')
          .then((component) => component.CommunityDeckAdvancedAnalysisPageComponent),
        data: { pageKey: 'publicCommunity' },
      },
      {
        path: 'community/decks/:id',
        loadComponent: () => import('./features/community/community-deck-detail-page/community-deck-detail-page.component')
          .then((component) => component.CommunityDeckDetailPageComponent),
        data: { pageKey: 'publicCommunity' },
      },
      {
        path: 'community/top-commanders',
        loadComponent: () => import('./features/community/community-card-preview-page/community-card-preview-page.component')
          .then((component) => component.CommunityCardPreviewPageComponent),
        data: {
          pageKey: 'publicCommunity',
          kind: 'commanders',
          title: 'Top Commanders',
          subtitle: 'Popular commanders from public CommanderZone decklists.',
          icon: 'trophy',
        },
      },
      {
        path: 'community/top-cards',
        loadComponent: () => import('./features/community/community-card-preview-page/community-card-preview-page.component')
          .then((component) => component.CommunityCardPreviewPageComponent),
        data: {
          pageKey: 'publicCommunity',
          kind: 'cards',
          title: 'Top Cards',
          subtitle: 'Popular Commander cards from public CommanderZone decklists.',
          icon: 'sparkles',
        },
      },
      {
        path: 'community/users/:username',
        loadComponent: () => import('./features/community/community-user-page/community-user-page.component')
          .then((component) => component.CommunityUserPageComponent),
        data: { pageKey: 'publicCommunity' },
      },
      {
        path: 'community/commanders/:slug',
        loadComponent: () => import('./features/community/community-discovery-detail-page/community-discovery-detail-page.component')
          .then((component) => component.CommunityDiscoveryDetailPageComponent),
        data: { pageKey: 'publicCommunity', kind: 'commander' },
      },
      {
        path: 'community/cards/:slug',
        loadComponent: () => import('./features/community/community-discovery-detail-page/community-discovery-detail-page.component')
          .then((component) => component.CommunityDiscoveryDetailPageComponent),
        data: { pageKey: 'publicCommunity', kind: 'card' },
      },
      AUTHENTICATED_DASHBOARD_ROUTE_GROUP,
    ],
  },
  {
    path: 'auth/login',
    loadComponent: () => import('./features/auth/auth-page/auth-page.component')
      .then((component) => component.AuthPageComponent),
    canActivate: [guestGuard],
    data: { pageKey: 'login' },
    title: 'Login | CommanderZone',
  },
  {
    path: 'auth/register',
    loadComponent: () => import('./features/auth/auth-page/auth-page.component')
      .then((component) => component.AuthPageComponent),
    canActivate: [guestGuard],
    data: { pageKey: 'register' },
    title: 'Sign up | CommanderZone',
  },
  {
    path: 'auth/password-reset',
    loadComponent: () => import('./features/auth/password-reset-page/password-reset-page.component')
      .then((component) => component.PasswordResetPageComponent),
    canActivate: [guestGuard],
    data: { pageKey: 'passwordReset' },
  },
  {
    path: 'email-verification',
    loadComponent: () => import('./features/auth/email-verification-page/email-verification-page.component')
      .then((component) => component.EmailVerificationPageComponent),
    data: { pageKey: 'emailVerification' },
  },
  {
    path: 'playtest',
    pathMatch: 'full',
    redirectTo: '/404',
    data: { pageKey: 'wildcardRedirect' },
  },
  {
    path: 'playtest/:id',
    loadComponent: () => import('./features/game/playtest/playtest-table.component')
      .then((component) => component.PlaytestTableComponent),
      canActivate: [playtestSessionGuard],
    data: { pageKey: 'game', playtest: true },
    title: () => {
      const key = 'playtestSession.label';
      return inject(TranslateService).get(key).pipe(
        map((label: unknown) => `${typeof label === 'string' && label !== key ? label : runtimeTranslationFallback(key)} | CommanderZone`),
      );
    },
  },
  {
    path: 'games/:id/debug',
    loadComponent: () => import('./features/game/game-debug/game-debug-page.component')
      .then((component) => component.GameDebugPageComponent),
    canActivate: [authGuard],
    data: { pageKey: 'gameDebug' },
    title: 'CommanderZone Debug',
  },
  {
    path: 'games/:id',
    loadComponent: () => import('./features/game/game-table/game-table.component')
      .then((component) => component.GameTableComponent),
    canActivate: [authGuard],
    data: { pageKey: 'game' },
    title: 'CommanderZone',
  },
  {
    path: '**',
    loadComponent: () => import('./features/not-found/not-found-page/not-found-page.component')
      .then((component) => component.NotFoundPageComponent),
    data: { pageKey: 'wildcardRedirect' },
  },
];
