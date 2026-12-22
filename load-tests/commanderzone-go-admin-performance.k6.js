import http from 'k6/http';
import { check } from 'k6';
import { Trend } from 'k6/metrics';

const go = __ENV.GO_URL || 'http://web-api:8092';
const php = __ENV.PHP_URL || 'http://api';
const durations = {};
for (const backend of ['go', 'php']) {
  for (const endpoint of ['users', 'summary', 'reports', 'moderation', 'messages', 'detail']) {
    durations[backend + '_' + endpoint] = new Trend(backend + '_' + endpoint, true);
  }
}
export const options = {
  vus: Number(__ENV.VUS || 5),
  duration: __ENV.DURATION || '30s',
  thresholds: {
    checks: ['rate==1'],
    http_req_failed: ['rate==0'],
    ...(__ENV.BACKEND === 'php' ? {} : {
      go_users: ['p(95)<500'],
      go_summary: ['p(95)<200'],
      go_reports: ['p(95)<200'],
      go_moderation: ['p(95)<200'],
      go_messages: ['p(95)<200'],
      go_detail: ['p(95)<200'],
    }),
  },
};

function normalized(value) {
  if (Array.isArray(value)) return value.map(normalized);
  if (value !== null && typeof value === 'object') {
    const result = {};
    for (const key of Object.keys(value).sort()) result[key] = normalized(value[key]);
    return result;
  }
  return value;
}

export function setup() {
  if (!__ENV.ADMIN_EMAIL || !__ENV.ADMIN_PASSWORD || !__ENV.TARGET_ID || !__ENV.REPORT_ID) {
    throw new Error('ADMIN_EMAIL, ADMIN_PASSWORD, TARGET_ID and REPORT_ID are required');
  }
  const response = http.post(go + '/auth/login',
    JSON.stringify({ email: __ENV.ADMIN_EMAIL, password: __ENV.ADMIN_PASSWORD }),
    { headers: { 'Content-Type': 'application/json' } });
  if (response.status !== 200 || !response.json('token')) {
    throw new Error('Temporary admin login failed');
  }
  return { token: response.json('token') };
}

export default function (data) {
  const target = __ENV.TARGET_ID;
  const report = __ENV.REPORT_ID;
  const endpoints = {
    users: '/admin/users?page=1&limit=30&status=all&sort=createdAt',
    summary: '/admin/reports/summary',
    reports: '/admin/reports?page=1&limit=30',
    moderation: '/admin/users/' + target + '/moderation',
    messages: '/admin/users/' + target + '/moderation/messages',
    detail: '/admin/reports/' + report,
  };
  const headers = { Authorization: 'Bearer ' + data.token };
  for (const [name, path] of Object.entries(endpoints)) {
    const backends = __ENV.BACKEND === 'go' ? [['go', go]] :
      __ENV.BACKEND === 'php' ? [['php', php]] : [['go', go], ['php', php]];
    const responses = {};
    for (const [backend, host] of backends) {
      const response = http.get(host + path, { headers, tags: { backend, endpoint: name, name } });
      durations[backend + '_' + name].add(response.timings.duration);
      if (response.status === 200) responses[backend] = response.json();
      check(response, {
        [backend + ' ' + name + ' 200']: r => r.status === 200,
        [backend + ' ' + name + ' routed']: r => backend !== 'go' || r.headers['X-Cz-Backend'] === 'go',
      });
    }
    if (__ENV.COMPARE === '1' && backends.length === 2) {
      check(responses, {
        [name + ' payload parity']: r => r.go !== undefined && r.php !== undefined &&
          JSON.stringify(normalized(r.go)) === JSON.stringify(normalized(r.php)),
      });
    }
  }
}
