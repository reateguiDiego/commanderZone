import { DOCUMENT, isPlatformBrowser } from '@angular/common';
import { ChangeDetectionStrategy, Component, Injector, PLATFORM_ID, computed, effect, inject, signal } from '@angular/core';
import { NavigationCancel, NavigationEnd, NavigationError, NavigationStart, Router, RouterOutlet } from '@angular/router';
import { takeUntilDestroyed, toObservable, toSignal } from '@angular/core/rxjs-interop';
import { map, of, switchMap, timer } from 'rxjs';
import { AuthStore } from '../core/auth/auth.store';
import { ContentSafetyService } from '../core/content-safety/content-safety.service';
import { AdsenseService } from '../core/ads/adsense.service';
import { GlobalLoadingFeaturePolicy } from '../core/loading/global-loading-feature-policy.service';
import { LoadingStore } from '../core/loading/loading.store';
import { RuntimeLanguageSelectorService } from '../core/localization/runtime-language-selector.service';
import { findSeoRouteByPath } from '../core/localization/seo-routes';
import { CookieConsentBannerComponent } from '../core/privacy/cookie-consent-banner/cookie-consent-banner.component';
import { NotFoundNavigationService } from '../core/routing/not-found-navigation.service';
import { RouteRobotsMetaService } from '../core/seo/route-robots-meta.service';
import { FooterDisclaimerComponent } from '../shared/components/footer-disclaimer/footer-disclaimer.component';
import { NoindexFooterDisclaimerComponent } from '../shared/components/noindex-footer-disclaimer/noindex-footer-disclaimer.component';
import { GlobalLoaderComponent } from '../shared/ui/global-loader/global-loader.component';
import { AppModalComponent } from '../shared/ui/app-modal/app-modal.component';
import { AppThemeService } from '../core/theme/app-theme.service';
import { AppBackgroundService } from '../core/ui/app-background.service';
import { RouteStylesService } from '../core/ui/route-styles.service';
import { PlaytestSetupModalComponent } from '../features/game/playtest/playtest-setup-modal.component';

const GLOBAL_LOADING_DISPLAY_DELAY_MS = 250;

@Component({
  selector: 'app-root',
  imports: [
    CookieConsentBannerComponent,
    AppModalComponent,
    FooterDisclaimerComponent,
    GlobalLoaderComponent,
    NoindexFooterDisclaimerComponent,
    PlaytestSetupModalComponent,
    RouterOutlet,
  ],
  templateUrl: './app.html',
  styleUrl: './app.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class App {
  private readonly adsense = inject(AdsenseService);
  private readonly auth = inject(AuthStore);
  readonly contentSafety = inject(ContentSafetyService);
  private readonly document = inject(DOCUMENT);
  private readonly routeRobots = inject(RouteRobotsMetaService);
  private readonly router = inject(Router);
  private readonly notFoundNavigation = inject(NotFoundNavigationService);
  private readonly injector = inject(Injector);
  private readonly platformId = inject(PLATFORM_ID);
  private readonly theme = inject(AppThemeService);
  private readonly routeStyles = inject(RouteStylesService);
  private readonly globalLoadingFeaturePolicy = inject(GlobalLoadingFeaturePolicy);
  private readonly runtimeLanguageSelector = inject(RuntimeLanguageSelectorService);
  readonly loading = inject(LoadingStore);
  private readonly currentPath = signal(this.initialPath());
  private deferredAuthInitialization = false;
  private readonly initialNavigationRequired = this.shouldShowInitialNavigationLoading(this.currentPath());
  private readonly navigationLoading = signal(this.initialNavigationRequired);
  private readonly initialNavigationFallback = signal(this.initialNavigationRequired);
  readonly showDisclaimer = computed(() => !this.isDisclaimerHiddenPath(this.currentPath()));
  readonly showNoindexDisclaimer = computed(() => this.isNoindexFooterDisclaimerPath(this.currentPath()));
  private readonly globalLoadingRequested = computed(
    () => this.navigationLoading()
      || this.loading.blocking()
      || (
        this.loading.requestsActive()
        && !this.isSeoLandingPath(this.currentPath())
        && !this.globalLoadingFeaturePolicy.skipsFeatureForUrl(this.currentPath())
      ),
  );
  private readonly delayedGlobalLoading = isPlatformBrowser(this.platformId)
    ? toSignal(
      toObservable(this.globalLoadingRequested).pipe(
        switchMap((requested) => requested
          ? timer(GLOBAL_LOADING_DISPLAY_DELAY_MS).pipe(map(() => true))
          : of(false)),
        ),
        { initialValue: false },
      )
    : this.globalLoadingRequested;
  readonly showGlobalLoading = computed(
    () => this.initialNavigationFallback() || this.loading.blocking() || this.delayedGlobalLoading(),
  );
  readonly showFooterDisclaimer = computed(
    () => this.showDisclaimer() && !this.globalLoadingRequested() && !this.initialNavigationFallback(),
  );
  readonly showNoindexFooterDisclaimer = computed(
    () => this.showNoindexDisclaimer() && !this.globalLoadingRequested() && !this.initialNavigationFallback(),
  );

  constructor() {
    effect(() => this.loading.setGlobalOverlayVisible(this.showGlobalLoading()));
    this.theme.initialize();

    if (isPlatformBrowser(this.platformId)) {
      this.deferredAuthInitialization = this.isLocalPlaytestPath(this.currentPath());
      if (!this.deferredAuthInitialization) void this.auth.initialize().catch(() => undefined);
    }

    this.routeRobots.initialize();
    this.syncRouteState(this.currentPath());
    this.router.events
      .pipe(takeUntilDestroyed())
      .subscribe((event) => {
        if (event instanceof NavigationStart) {
          if (this.deferredAuthInitialization && !this.isLocalPlaytestPath(this.normalizedPath(event.url))) {
            this.deferredAuthInitialization = false;
            void this.auth.initialize().catch(() => undefined);
          }
          this.navigationLoading.set(true);
          this.syncRouteState(event.url);
          return;
        }

        if (event instanceof NavigationEnd) {
          this.syncRouteState(event.urlAfterRedirects);
          this.notFoundNavigation.recordNavigationEnd(event.urlAfterRedirects, this.isCurrentNotFoundRoute());
          this.navigationLoading.set(false);
          this.initialNavigationFallback.set(false);
          return;
        }

        if (event instanceof NavigationCancel || event instanceof NavigationError) {
          this.navigationLoading.set(false);
          this.initialNavigationFallback.set(false);
          this.syncRouteState(this.router.url);
        }
      });
  }

  private syncRouteState(url: string): void {
    const path = this.normalizedPath(url);
    this.currentPath.set(path);
    this.routeStyles.applyForPath(path);

    if (isPlatformBrowser(this.platformId)) {
      const isDashboardShellPath = this.isDashboardShellPath(path);

      if (isDashboardShellPath) {
        this.injector.get(AppBackgroundService).setDashboardMode(path === '/dashboard');
      } else {
        this.document.body.classList.remove('dashboard-background');
        this.document.documentElement.style.removeProperty('--app-session-background');
      }
    }
  }

  private normalizedPath(url: string): string {
    return url.split(/[?#]/)[0];
  }

  private isLocalPlaytestPath(path: string): boolean {
    return /^\/playtest\/[^/]+\/?$/.test(path);
  }

  private initialPath(): string {
    if (!isPlatformBrowser(this.platformId)) {
      return this.normalizedPath(this.router.url);
    }

    return this.normalizedPath(this.document.location.pathname);
  }

  private shouldShowInitialNavigationLoading(path: string): boolean {
    return isPlatformBrowser(this.platformId)
      && !this.router.navigated
      && this.isNoindexAppPath(path);
  }

  private isDisclaimerHiddenPath(path: string): boolean {
    return this.isNoindexAppPath(path);
  }

  private isSeoLandingPath(path: string): boolean {
    return findSeoRouteByPath(path) !== undefined;
  }

  private isDashboardShellPath(path: string): boolean {
    const segments = path.split('/').filter(Boolean);
    const firstSegment = segments[0];

    return [
      'admin',
      'cards',
      'community',
      'dashboard',
      'decks',
      'rooms',
      'table-assistant',
    ].includes(firstSegment);
  }

  private isNoindexAppPath(path: string): boolean {
    const segments = path.split('/').filter(Boolean);
    const firstSegment = segments[0];

    if (!firstSegment) {
      return false;
    }

    return [
      'admin',
      'contact',
      'auth',
      'cards',
      'dashboard',
      'decks',
      'email-verification',
      'games',
      'room',
      'rooms',
      'table-assistant',
      'welcome',
    ].includes(firstSegment);
  }

  private isNoindexFooterDisclaimerPath(path: string): boolean {
    const segments = path.split('/').filter(Boolean);
    const firstSegment = segments[0];

    if (!firstSegment || firstSegment === 'games') {
      return false;
    }

    if (firstSegment === 'admin') {
      return false;
    }

    if (this.isAuthEntryPath(path)) {
      return false;
    }

    if (firstSegment === 'table-assistant' && segments.length > 1) {
      return false;
    }

    return this.isNoindexAppPath(path);
  }

  private isAuthEntryPath(path: string): boolean {
    const segments = path.split('/').filter(Boolean);

    return segments.length === 2
      && segments[0] === 'auth'
      && ['login', 'register'].includes(segments[1]);
  }

  private isCurrentNotFoundRoute(): boolean {
    let route = this.router.routerState.snapshot.root;
    while (route.firstChild) {
      route = route.firstChild;
    }

    return route.routeConfig?.path === '**';
  }
}
