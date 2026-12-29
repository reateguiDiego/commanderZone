import execution from 'k6/execution';
import http from 'k6/http';
import { sleep } from 'k6';
import { Counter } from 'k6/metrics';
import * as games from './commanderzone-production.k6.js';
import * as web from './commanderzone-navigation.k6.js';

const navigators = Number(__ENV.MIXED_NAVIGATORS);
const players = games.options.scenarios.commander_load.vus;
const dryRun = __ENV.DRY_RUN === '1';
const lead = 30;
const hold = Number(__ENV.DURATION?.match(/^(\d+)m$/)?.[1]) * 60;
const seconds = dryRun ? 30 : hold;
const completed = new Counter('cz_mixed_navigation_cycles');

if (!Number.isInteger(navigators) || navigators < 1 || navigators + players > 500 ||
    !Number.isInteger(seconds) || seconds < 1 || __ENV.NAVIGATION_MIX !== 'navigation') {
  throw new Error('Mixed traffic requires distinct test accounts, a duration in minutes and the navigation profile.');
}

export const options = {
  ...games.options,
  scenarios: {
    browsing: {
      executor: 'constant-vus', vus: navigators, exec: 'browse',
      duration: `${seconds + lead + 30}s`, gracefulStop: '20s',
    },
    commander_load: {
      ...games.options.scenarios.commander_load, exec: 'play', startTime: `${lead}s`,
    },
  },
  thresholds: {
    ...games.options.thresholds,
    ...web.options.thresholds,
    cz_mixed_navigation_cycles: [`count>=${navigators}`],
    cz_ws_ready_ms: ['p(95)<1500'],
    cz_ws_sockets_ready: [`count==${players}`],
  },
};

export function setup() {
  const browsing = web.setup();
  const gameplay = games.setup();
  return { browsing, gameplay };
}

let navigator;
export function browse(data) {
  if (!navigator) {
    const slot = execution.scenario.iterationInTest;
    navigator = data.browsing.users[slot];
    if (!navigator) throw new Error('Missing navigator account.');
    // Setup can take longer than the access token lifetime. Rotate each
    // navigator's own session before the first read, staggering the requests.
    sleep(slot % 10 / 10);
    const response = http.post(`${__ENV.API_BASE_URL}/auth/refresh`, '{}', {
      headers: { 'Content-Type': 'application/json' },
      cookies: { 'commanderzone.refresh': navigator.refresh },
      tags: { endpoint: 'auth_refresh' },
      timeout: '15s',
    });
    const token = response.status === 200 ? response.json()?.token : null;
    if (!token) {
      throw new Error(`Navigator refresh failed (HTTP ${response.status})`);
    }
    navigator.token = token;
  }
  web.navigate(navigator);
  completed.add(1);
}

export function play(data) {
  const slot = execution.scenario.iterationInTest;
  // Tables start together. Within each table, let seats join in order.
  sleep(data.gameplay.users[slot].seatIndex * 0.25);
  games.play(data.gameplay, slot);
}

export function teardown(data) {
  games.teardown(data.gameplay);
}

export function handleSummary(data) {
  const report = games.handleSummary(data);
  const manifest = JSON.parse(report['/reports/manifest.json']);
  report['/reports/manifest.json'] = JSON.stringify({
    ...manifest, navigators, players, totalUsers: navigators + players,
    commit: __ENV.DEPLOYED_COMMIT || 'unverified',
  }, null, 2);
  return report;
}
