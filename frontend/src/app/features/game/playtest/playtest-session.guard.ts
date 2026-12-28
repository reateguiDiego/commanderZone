import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';
import { AuthStore } from '../../../core/auth/auth.store';
import { PlaytestLaunchService } from './playtest-launch.service';
import { isPlaytestSessionId, PlaytestPersistenceService } from './playtest-persistence.service';
import { PlaytestLoadingService } from './playtest-loading.service';

export const playtestSessionGuard: CanActivateFn = async route => {
  const auth = inject(AuthStore);
  const router = inject(Router);
  const launch = inject(PlaytestLaunchService);
  const persistence = inject(PlaytestPersistenceService);
  const loading = inject(PlaytestLoadingService);
  const sessionId = route.paramMap.get('id') ?? '';
  // Only local data is exposed here. Online routes still require normal authentication.
  const userId = auth.user()?.id;
  if (userId && isPlaytestSessionId(sessionId)) {
    if (launch.isPending(sessionId)) return true;
    const finish = loading.track();
    try {
      if (await persistence.restoreAsync(sessionId, userId)) return true;
    } finally {
      finish();
    }
  }
  return router.parseUrl('/404');
};
