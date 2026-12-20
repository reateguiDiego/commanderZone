import http from 'k6/http';
import execution from 'k6/execution';
import { check, sleep } from 'k6';
import { Rate } from 'k6/metrics';
const api = __ENV.API_BASE_URL || 'http://api';
const target = __ENV.TARGET_BASE_URL || api;
const users = Number(__ENV.USERS || 100);
const servedByGo = new Rate('cz_served_by_go');
export const options = { setupTimeout: '10m', scenarios: { summaries: { executor: 'constant-vus', vus: users, duration: __ENV.DURATION || '60s' } }, thresholds: { checks: ['rate==1'], http_req_failed: ['rate<0.01'] }, summaryTrendStats: ['avg','med','p(95)','p(99)','count'] };
const paths = ['/friends/summary','/messages/summary'];
function params(token, path) { return { headers: { Authorization: `Bearer ${token}` }, tags: { endpoint:path } }; }
export function setup() {
  const tokens = [];
  for (let i=1;i<=users;i++) {
    const response=http.post(`${api}/auth/login`, JSON.stringify({email:`test${String(i).padStart(2,'0')}@test.com`, password:__ENV.USER_PASSWORD}), {headers:{'Content-Type':'application/json'}, tags:{endpoint:'login'}});
    if(response.status!==200 || !response.json('token')) throw new Error(`Login failed for test ${i}: ${response.status}`);
    const token=response.json('token');
    for (const path of paths) {
      const a=http.get(api+path,params(token,path));
      const b=http.get(target+path,params(token,path));
      if(a.status!==200 || b.status!==200 || JSON.stringify(a.json(),Object.keys(a.json()).sort())!==JSON.stringify(b.json(),Object.keys(b.json()).sort())) throw new Error(`Parity failed for ${i} ${path}: ${a.status}/${b.status}`);
    }
    tokens.push(token);
  }
  return tokens;
}
export default function(tokens) {
  const token=tokens[execution.vu.idInTest-1];
  for(const path of paths){
    const r=http.get(target+path,params(token,path));
    check(r,{'HTTP 200':x=>x.status===200});
    servedByGo.add(r.headers['X-Cz-Backend']==='go');
  }
  sleep(1);
}
