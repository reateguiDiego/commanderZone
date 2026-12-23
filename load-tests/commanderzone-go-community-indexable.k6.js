import http from 'k6/http';
import {check} from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go='http://web-api:8092';
function canon(x){if(Array.isArray(x))return x.map(canon);if(x&&typeof x==='object')return Object.fromEntries(Object.keys(x).sort().map(k=>[k,canon(x[k])]));return x;}
export default function(){
 const a=http.get(api+'/community/indexable'),b=http.get(go+'/community/indexable');
 check(b,{'index Go':r=>r.status===200&&r.headers['X-Cz-Backend']==='go','index parity':r=>JSON.stringify(canon(r.json()))===JSON.stringify(canon(a.json()))});
 if(JSON.stringify(canon(a.json()))!==JSON.stringify(canon(b.json())))console.log(JSON.stringify({php:a.json(),go:b.json()}).slice(0,2000));
 const cached=http.get(go+'/community/indexable');
 check(cached,{'index cached':r=>r.headers['X-Cz-Cache']==='hit'&&r.body===b.body});
}
