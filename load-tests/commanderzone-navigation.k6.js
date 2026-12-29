import http from 'k6/http';
import execution from 'k6/execution';
import { check, sleep } from 'k6';
import { Counter, Rate, Trend } from 'k6/metrics';

const API = (__ENV.API_BASE_URL || 'http://127.0.0.1:8000').replace(/\/+$/, '');
const USERS = Number.parseInt(__ENV.MIXED_NAVIGATORS || __ENV.USERS || '50', 10);
const PROFILE = __ENV.PROFILE || 'baseline';
const MIX = __ENV.NAVIGATION_MIX || 'navigation';
const COLD = __ENV.ANALYSIS_STATE === 'cold';
const FIXTURES = __ENV.ANALYSIS_FIXTURES ? JSON.parse(open(__ENV.ANALYSIS_FIXTURES)) : null;
if (COLD && (!Array.isArray(FIXTURES) || FIXTURES.length < USERS || FIXTURES.some(f => !Array.isArray(f.deckIds) || !f.deckIds.length) || !(MIX in { basic:1, advanced:1, bracket:1 }))) throw new Error('Cold runs require nonempty ANALYSIS_FIXTURES for every user and one analysis kind.');
const RAMP = __ENV.RAMP_DURATION || '1m';
const HOLD = __ENV.DURATION || '10m';
const TERMS = (__ENV.FRIEND_SEARCH_TERMS || 'es,test,test01,zznomatchzz').split(',');
const duration = new Trend('cz_navigation_endpoint_ms', true);
const errors = new Rate('cz_navigation_endpoint_errors');
const requests = new Counter('cz_navigation_requests');
const bytes = new Counter('cz_navigation_response_bytes');
const waiting = new Trend('cz_navigation_waiting_ms', true);
const receiving = new Trend('cz_navigation_receiving_ms', true);
const encodings = new Counter('cz_navigation_response_encoding');
const varied = __ENV.WEB_VARIETY === '1' && MIX === 'web';
const WEB_VERSION = varied ? 'web-editor-v3-varied' : 'web-editor-v2-gzip';
const seenSearches = new Set();
const searchLatency = new Trend('cz_web_search_ms', true);
const searchTerms = {
  cards_search_prefix: ['sol', 'dra', 'ang', 'elf', 'swo', 'cou', 'lan', 'fir', 'arc', 'bea'],
  cards_search_name: ['Sol Ring', 'Arcane Signet', 'Lightning Bolt', 'Birds of Paradise', 'Counterspell', 'Swords to Plowshares', 'Path to Exile', 'Command Tower', 'Cultivate', 'Dark Ritual'],
  cards_search_localized: ['anillo', 'espada', 'dragón', 'ángel', 'bosque', 'fuego', 'tierra', 'isla', 'torre', 'llama'],
  cards_search_filtered_page: ['dragon', 'angel', 'vampire', 'wizard', 'zombie', 'warrior', 'goblin', 'spirit', 'demon', 'knight'],
  cards_search_empty: ['zznomatchzz', 'zzemptyzz', 'zzmissingzz', 'zzinvalidzz', 'zzabsentzz', 'zzunknownzz', 'zznonezz', 'zzblankzz', 'zzvoidzz', 'zznotfoundzz'],
};

function variedSearch(path, endpoint) {
  const terms = searchTerms[endpoint];
  if (!terms) return path;
  // Stagger the changes so each user repeats a search for five cycles.
  const index = __VU - 1 + USERS * Math.floor((execution.vu.iterationInScenario + (__VU - 1) % 5) / 5);
  const term = terms[index % terms.length];
  const group = Math.floor(index / terms.length);
  const localized = endpoint === 'cards_search_localized';
  const lang = (localized ? ['es', 'pt', 'it', 'fr'] : ['en', 'es', 'fr', 'de'])[group % 4];
  const sort = ['relevance', 'name_asc', 'mana_value_asc', 'name_desc', 'mana_value_desc'][Math.floor(group / 4) % 5];
  const page = endpoint === 'cards_search_filtered_page' ? 2 + Math.floor(group / 20) % 3 : 1 + Math.floor(group / 20) % 3;
  const filter = endpoint === 'cards_search_filtered_page'
    ? ['&commanderLegal=true', '&commanderLegal=true&types=creature', '&commanderLegal=true&colors=R'][Math.floor(group / 20) % 3]
    : '';
  return `/cards/search?q=${encodeURIComponent(term)}&lang=${lang}&limit=25&page=${page}&sort=${sort}${filter}`;
}
const incomplete = new Rate('cz_navigation_incomplete');
const navigation = [
  ['/me', 'me'], ['/rooms', 'rooms'], ['/rooms/current', 'rooms_current'],
  ['/decks', 'decks'], ['/decks/summary', 'decks_summary'], ['/deck-folders', 'deck_folders'],
  ['/friends/summary', 'friends_summary'], ['/messages/summary', 'messages_summary'],
  ['/community', 'community'], ['/community/decks', 'community_decks'],
];
const analyses = { basic: 'deck_analysis', advanced: 'deck_advanced_analysis', bracket: 'deck_bracket' };
const webReads = [
  ['/decks?limit=25', 'decks'], ['/decks/summary', 'decks_summary'], ['/deck-folders', 'deck_folders'],
  ['/cards/search/options', 'cards_search_options'], ['/cards/languages', 'cards_languages'],
  ['/cards/search?q=sol&lang=en&limit=25', 'cards_search_prefix'],
  ['/cards/search?q=Sol%20Ring&lang=en&limit=25', 'cards_search_name'],
  ['/cards/search?q=anillo&lang=es&limit=25', 'cards_search_localized'],
  ['/cards/search?q=dragon&commanderLegal=true&lang=en&limit=25&page=2', 'cards_search_filtered_page'],
  ['/cards/search?q=zznomatchzz&lang=en&limit=25', 'cards_search_empty'],
];
if (!['navigation', 'panels', 'basic', 'advanced', 'bracket', 'mixed', 'web'].includes(MIX)) throw new Error('Invalid NAVIGATION_MIX');
const endpoints = MIX === 'web' ? [...webReads.map(p => p[1]), 'deck_detail', 'deck_editor_tokens']
  : MIX === 'mixed' ? [...navigation.map(p => p[1]), analyses.basic, analyses.advanced]
  : MIX in analyses ? [analyses[MIX]]
  : [...navigation.map(p => p[1]), ...(MIX === 'panels' ? ['friends', 'messages', 'friends_search'] : [])];
const thresholds = { cz_navigation_incomplete: ['rate==0'] };
for (const endpoint of endpoints) {
  const tags = `{endpoint:${endpoint},phase:stable}`;
  const analysis = Object.values(analyses).includes(endpoint);
  thresholds[`cz_navigation_endpoint_ms${tags}`] = analysis ? ['p(95)<1500', 'p(99)<3000'] : ['p(95)<500', 'p(99)<1000'];
  thresholds[`cz_navigation_endpoint_errors${tags}`] = ['rate<0.01'];
  thresholds[`cz_navigation_requests${tags}`] = ['count>0'];
  if (analysis && (__ENV.ANALYSIS_STATE || 'warm') === 'warm') {
    thresholds[`cz_navigation_endpoint_ms{endpoint:${endpoint},phase:stable,snapshot:fresh}`] = ['p(95)<500', 'p(99)<1000'];
    thresholds[`cz_navigation_requests{endpoint:${endpoint},phase:stable,snapshot:fresh}`] = ['count>0'];
  }
}
export const options = {
  setupTimeout: '30m',
  scenarios: { authenticated_navigation: COLD
    ? { executor: 'per-vu-iterations', vus: USERS, iterations: Math.min(...FIXTURES.map(f => f.deckIds.length)), maxDuration: HOLD }
    : PROFILE === 'ci'
    ? { executor: 'per-vu-iterations', vus: Math.min(USERS, 5), iterations: 2, maxDuration: '2m' }
    : { executor: 'ramping-vus', startVUs: 0, stages: [
      { duration: RAMP, target: USERS }, { duration: HOLD, target: USERS }, { duration: RAMP, target: 0 },
    ], gracefulRampDown: '30s' } },
  thresholds,
  summaryTrendStats: ['count', 'min', 'avg', 'med', 'p(95)', 'p(99)', 'max'],
};
function milliseconds(value) {
  const match = /^(\d+(?:\.\d+)?)(ms|s|m|h)$/.exec(value);
  if (!match) throw new Error(`Invalid duration ${value}`);
  return Number(match[1]) * ({ ms: 1, s: 1000, m: 60000, h: 3600000 })[match[2]];
}
function phase() {
  if (__ENV.MIXED_NAVIGATORS) {
    const elapsed = Date.now() - execution.scenario.startTime;
    const lead = 30000;
    if (elapsed < lead) return 'ramp_up';
    return elapsed < lead + milliseconds(HOLD) ? 'stable' : 'ramp_down';
  }
  if (PROFILE === 'ci' || COLD) return 'stable';
  const elapsed = Date.now() - execution.scenario.startTime;
  return elapsed < milliseconds(RAMP) ? 'ramp_up' : elapsed < milliseconds(RAMP) + milliseconds(HOLD) ? 'stable' : 'ramp_down';
}
function params(token, endpoint, stage = phase()) {
  return { headers: { Authorization: `Bearer ${token}`, Accept: 'application/json',
    ...(MIX === 'web' ? { 'Accept-Encoding': 'gzip' } : {}) }, tags: { endpoint, phase: stage }, timeout: '15s' };
}
function body(response) { try { return response.json(); } catch (_) { return null; } }
function responseHeader(response, name) {
  const key = Object.keys(response.headers || {}).find(key => key.toLowerCase() === name);
  return key ? String(response.headers[key]) : '';
}
function observe(response, endpoint, stage, analysis = false) {
  const data = body(response);
  const failed = response.status !== 200 || data === null;
  const snapshot = analysis ? (data?.snapshot?.hit === true ? 'fresh' : 'cold') : 'none';
  const tags = { endpoint, phase: stage, snapshot, traffic_type: analysis ? 'deck_analysis' : 'light_read',
    visit: execution.vu.iterationInScenario === 0 ? 'first' : 'repeat' };
  duration.add(response.timings.duration, tags); errors.add(failed, tags); requests.add(1, tags);
  bytes.add(unescape(encodeURIComponent(response.body || '')).length, tags);
  if (MIX === 'web') {
    const rawEncoding = responseHeader(response, 'content-encoding').trim().toLowerCase();
    const encoding = !rawEncoding ? 'absent' : ['gzip', 'br', 'zstd', 'deflate', 'identity'].includes(rawEncoding) ? rawEncoding : 'other';
    waiting.add(response.timings.waiting, tags);
    receiving.add(response.timings.receiving, tags);
    encodings.add(1, { ...tags, encoding });
    if (['deck_detail', 'deck_editor_tokens', 'cards_languages'].includes(endpoint)) {
      const requestId = responseHeader(response, 'x-request-id');
      console.log(JSON.stringify({ event: 'web_transport', scenarioVersion: WEB_VERSION,
        capturedAt: new Date().toISOString(), endpoint, phase: stage, status: response.status,
        requestId: /^[a-zA-Z0-9_-]{1,100}$/.test(requestId) ? requestId : null,
        encoding, duration_ms: response.timings.duration, waiting_ms: response.timings.waiting,
        receiving_ms: response.timings.receiving,
        decoded_body_bytes: unescape(encodeURIComponent(response.body || '')).length }));
    }
  }
  check(response, { [`${endpoint} succeeds`]: () => !failed }, tags);
  return data;
}
function read(path, endpoint, user, analysis = false) {
  const stage = phase();
  const response = http.get(`${API}${path}`, params(user.token, endpoint, stage));
  if (varied && searchTerms[endpoint]) {
    const visit = seenSearches.has(path) ? 'repeat' : 'first';
    seenSearches.add(path);
    searchLatency.add(response.timings.duration, { endpoint, phase: stage, visit });
  }
  return observe(response, endpoint, stage, analysis);
}
function analysisPath(user) {
  return `/decks/${user.deckId}/analysis${user.kind === 'advanced' ? '/advanced' : user.kind === 'bracket' ? '?view=bracket' : ''}`;
}
export function setup() {
  if (!__ENV.USER_PASSWORD) throw new Error('USER_PASSWORD is required');
  const users = [];
  for (let i = 1; i <= USERS; ++i) {
    const login = http.post(`${API}/auth/login`, JSON.stringify({ email: `test${String(i).padStart(2, '0')}@test.com`, password: __ENV.USER_PASSWORD }), {
      headers: { 'Content-Type': 'application/json', ...(MIX === 'web' ? { 'Accept-Encoding': 'gzip' } : {}) }, tags: { endpoint: 'auth_login', phase: 'setup' },
    });
    const token = body(login)?.token;
    if (login.status !== 200 || !token) throw new Error(`Test-account login failed (${i}, HTTP ${login.status})`);
    const user = { token };
    if (__ENV.MIXED_NAVIGATORS) {
      user.refresh = login.cookies['commanderzone.refresh']?.[0]?.value;
      if (!user.refresh) throw new Error(`Missing refresh cookie for navigator ${i}`);
    }
    if (MIX === 'web') {
      const response = http.get(`${API}/decks?limit=1`, params(token, 'web_fixture', 'setup'));
      user.deckId = body(response)?.data?.[0]?.id;
      user.deckSlug = body(response)?.data?.[0]?.slug;
      if (response.status !== 200 || !user.deckId) throw new Error(`Web fixture missing for account ${i}`);
    }
    const kind = MIX === 'mixed' ? (i % 10 === 0 ? 'advanced' : i % 10 === 9 ? 'basic' : null) : MIX in analyses ? MIX : null;
    if (kind) {
      const decks = body(http.get(`${API}/decks?limit=1`, params(token, 'analysis_fixture', 'setup')));
      user.deckId = decks?.data?.[0]?.id;
      if (!user.deckId) throw new Error(`Analysis fixture missing for account ${i}`);
      user.kind = kind;
      if (COLD) {
        const fixture = FIXTURES.find(f => f.email === `test${String(i).padStart(2, '0')}@test.com`);
        if (!fixture?.deckIds?.length) throw new Error(`Cold fixture missing (${i})`);
        user.deckIds = fixture.deckIds;
      }
      if ((__ENV.ANALYSIS_STATE || 'warm') === 'warm') {
        if (http.get(`${API}${analysisPath(user)}`, params(token, analyses[kind], 'setup')).status !== 200) throw new Error(`Analysis warm-up failed (${i})`);
      }
    }
    users.push(user);
  }
  return { users };
}
export function navigate(user) {
  if (MIX === 'web') {
    const paths = [...webReads.slice(0, 3),
      [user.deckSlug ? `/decks/by-slug/${encodeURIComponent(user.deckSlug)}` : `/decks/${user.deckId}`, 'deck_detail'],
      [`/decks/${user.deckId}/tokens/editor`, 'deck_editor_tokens'],
      ...webReads.slice(3)];
    for (const [path, endpoint] of paths) {
      const result = read(varied ? variedSearch(path, endpoint) : path, endpoint, user);
      if (endpoint === 'deck_detail') incomplete.add(result?.deck?.id !== user.deckId);
      if (endpoint === 'deck_editor_tokens') {
        incomplete.add(!Array.isArray(result?.data) || !Array.isArray(result?.unresolved) ||
          !result?.tokens || typeof result.tokens !== 'object' ||
          (Array.isArray(result?.data) && result.data.some(entry => !result.tokens?.[entry.tokenRef])));
      }
      if (endpoint.startsWith('cards_search_') && endpoint !== 'cards_search_options') {
        incomplete.add(!Array.isArray(result?.data));
      }
      // Tokens follow the detail load without a simulated user action between them.
      // Other actions retain the browsing pace; this is not a browser waterfall replay.
      if (endpoint !== 'deck_detail') sleep(1);
    }
  } else if (user.kind) {
    if (COLD) user.deckId = user.deckIds[execution.vu.iterationInScenario];
    const result = read(analysisPath(user), analyses[user.kind], user, true);
    if (COLD) incomplete.add(result?.snapshot?.hit !== false);
  }
  else {
    for (const [path, endpoint] of navigation) read(path, endpoint, user);
    if (MIX === 'panels') {
      read('/friends', 'friends', user); read('/messages', 'messages', user);
      const stage = phase();
      const results = http.batch(TERMS.map(term => ({ method: 'GET', url: `${API}/friends/search?q=${encodeURIComponent(term)}`, params: params(user.token, 'friends_search', stage) })));
      for (const response of results) {
        const data = observe(response, 'friends_search', stage);
        incomplete.add(!Array.isArray(data?.data) || data.data.length > 8);
      }
    }
  }
  incomplete.add(false);
  sleep(Number.parseFloat(__ENV.THINK_SECONDS || '1'));
}
export default function (data) {
  navigate(data.users[(__VU - 1) % data.users.length]);
}
export function handleSummary(data) {
  return { '/reports/k6-summary.json': JSON.stringify(data, null, 2),
    '/reports/navigation-report.json': JSON.stringify({ generatedAt: new Date().toISOString(), mix: MIX, users: USERS,
      scenarioVersion: MIX === 'web' ? WEB_VERSION : 'navigation-v1', transportEncodingPolicy: MIX === 'web' ? 'explicit-gzip' : 'k6-default',
      commit: __ENV.DEPLOYED_COMMIT || 'unverified', profile: PROFILE, analysisState: __ENV.ANALYSIS_STATE || 'warm', metrics: data.metrics }, null, 2),
    stdout: `Navigation report: ${MIX}, ${USERS} users; endpoint gates exported to /reports.\n` };
}
