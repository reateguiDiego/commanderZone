import http from 'k6/http';
import { check } from 'k6';
import { Trend } from 'k6/metrics';

const base = __ENV.AUTH_BASE_URL || 'http://web-api:8092';
const expected = __ENV.AUTH_EXPECT_BACKEND || 'go';
const users = Number(__ENV.AUTH_VUS || 10);
const prefix = __ENV.AUTH_FIXTURE_PREFIX || 'go-auth88-perf';
const password = __ENV.AUTH_FIXTURE_PASSWORD;
const login = new Trend('auth_login_ms', true);
const profile = new Trend('auth_profile_ms', true);
const refresh = new Trend('auth_refresh_ms', true);
const logout = new Trend('auth_logout_ms', true);
export const options = {
  scenarios: { auth: { executor: 'per-vu-iterations', vus: users, iterations: Number(__ENV.AUTH_ITERATIONS || 3), maxDuration: '5m' } },
  thresholds: {
    checks: ['rate==1'],
    http_req_failed: ['rate==0'],
    ...(expected === 'go' ? {
      auth_login_ms: ['p(95)<' + (__ENV.AUTH_LOGIN_P95_MS || (users <= 10 ? 3000 : 5000))],
      auth_profile_ms: ['p(95)<' + (__ENV.AUTH_PROFILE_P95_MS || (users <= 10 ? 250 : 750))],
      auth_refresh_ms: ['p(95)<' + (__ENV.AUTH_REFRESH_P95_MS || (users <= 10 ? 300 : 500))],
      auth_logout_ms: ['p(95)<' + (__ENV.AUTH_LOGOUT_P95_MS || (users <= 10 ? 300 : 500))],
    } : {}),
  },
};
function verify(res, status, metric) {
  metric.add(res.timings.duration);
  if (!check(res, { [metric.name + ' status']: r => r.status === status, [metric.name + ' backend']: r => expected !== 'go' || r.headers['X-Cz-Backend'] === 'go' })) {
    throw new Error(metric.name + ' failed: ' + res.status);
  }
}
export default function () {
  const email = prefix + '-' + __VU + '@example.test';
  const params = { headers: { 'Content-Type': 'application/json' } };
  const signed = http.post(base + '/auth/login', JSON.stringify({ email, password }), params);
  verify(signed, 200, login);
  const headers = { Authorization: 'Bearer ' + signed.json('token') };
  verify(http.get(base + '/me', { headers }), 200, profile);
  const renewed = http.post(base + '/auth/refresh', '{}', params);
  verify(renewed, 200, refresh);
  verify(http.post(base + '/auth/logout', '{}', params), 204, logout);
}

