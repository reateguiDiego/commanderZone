import http from 'k6/http';
import {check} from 'k6';
import {Trend} from 'k6/metrics';
const warm=new Trend('community_warm_ms',true);
const php=new Trend('community_php_ms',true);
export const options={scenarios:{warm:{executor:'constant-vus',vus:10,duration:'30s'}},thresholds:{checks:['rate==1'],community_warm_ms:['p(95)<250']}};
const api='http://api',go='http://web-api:8092';
const paths=['/community','/community/decks','/community/users/diego','/community/top-commanders','/community/top-cards','/community/indexable'];
export function setup(){
 for(const path of paths){
  const first=http.get(go+path),second=http.get(go+path),legacy=http.get(api+path);
  if(first.status!==200||second.status!==200||second.headers['X-Cz-Cache']!=='hit'||legacy.status!==200)throw Error('warmup failed '+path);
  console.log(JSON.stringify({path,coldMs:first.timings.duration,warmMs:second.timings.duration,phpMs:legacy.timings.duration}));
 }
}
export default function(){
 const path=paths[(__ITER+__VU)%paths.length];
 const r=http.get(go+path);
 warm.add(r.timings.duration,{path});
 check(r,{'Go response':r=>r.status===200&&r.headers['X-Cz-Backend']==='go','cache hit':r=>r.headers['X-Cz-Cache']==='hit'});
 const baseline=http.get(api+path);
 php.add(baseline.timings.duration,{path});
 check(baseline,{'PHP response':r=>r.status===200});
}
