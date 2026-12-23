import http from 'k6/http';
import { check } from 'k6';
export const options = { vus: 1, iterations: 1, thresholds: { checks: ['rate==1'] } };
const api = 'http://api', go = 'http://web-api:8092';
function canonical(value) {
  if (Array.isArray(value)) return value.map(canonical);
  if (value && typeof value === 'object') return Object.fromEntries(Object.keys(value).sort().map(key => [key, canonical(value[key])]));
  return value;
}
export default function () {
  const cases = ['', '?page=2', '?page=99999', '?page=-1', '?format=COMMANDER', '?format=invalid', '?colors=U', '?colors=W,U', '?colors=C', '?colors=CU', '?bracket=3', '?bracket=9', '?q=Island', '?commander=Braids', '?lang=es', '?lang=en&q=%25', '?lang=invalid'];
  for (const query of cases) {
    const path = '/community/decks' + query;
    const expected = http.get(api + path);
    const actual = http.get(go + path);
    const equal = expected.status === actual.status && JSON.stringify(canonical(expected.json())) === JSON.stringify(canonical(actual.json()));
    if (!equal) console.log(JSON.stringify({ query, expected: expected.json(), actual: actual.json() }).slice(0, 10000));
    check(actual, { [query + ' parity']: () => equal, [query + ' Go']: r => r.headers['X-Cz-Backend'] === 'go' });
  }
  if (__ENV.PAGINATION_FIXTURE === '1') {
    const path = '/community/decks?q=Phase61%20pagination';
    const first = http.get(go + path);
    const second = http.get(go + path + '&page=2');
    const beyond = http.get(go + path + '&page=999');
    check(first, {'first page':r=>r.json('decks').length===20&&r.json('total')===21&&r.json('hasMore')===true&&r.json('totalPages')===2});
    check(second, {'second page':r=>r.json('decks').length===1&&r.json('page')===2&&r.json('hasMore')===false,'disjoint pages':r=>!first.json('decks').some(d=>d.id===r.json('decks')[0].id),'ranking':r=>r.json('decks')[0].name==='Phase61 pagination 21'});
    check(beyond, {'clamped page':r=>JSON.stringify(canonical(r.json()))===JSON.stringify(canonical(second.json()))});
  }
}