import http from 'k6/http';
import { check } from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go='http://web-api:8092';
function canonical(x){if(Array.isArray(x))return x.map(canonical);if(x!==null&&typeof x==='object')return Object.fromEntries(Object.keys(x).sort().map(k=>[k,canonical(x[k])]));return x;}
export default function(){
 for (const n of [1,2,3]){
  const login=http.post(api+'/auth/login',JSON.stringify({email:`test0${n}@test.com`,password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});
  if(login.status!==200)throw Error('login failed '+login.status);
  const p={headers:{Authorization:`Bearer ${login.json('token')}`}};
  for(const path of ['/friends','/friends/requests/incoming','/friends/requests/outgoing','/friends/search?q=test','/friends/search?q=x','/messages','/friends/summary','/messages/summary']){
   const a=http.get(api+path,p),b=http.get(go+path,p);
   const exact=a.status===200&&b.status===200&&JSON.stringify(canonical(a.json()))===JSON.stringify(canonical(b.json()));
   if(!exact) console.log(JSON.stringify({php:a.json(),go:b.json()})); const direct=b.headers['X-Cz-Backend']==='go';
   console.log(`${n} ${path} parity=${exact} direct=${direct}`);
   check(b,{[`${path} parity`]:()=>exact,[`${path} direct`]:()=>direct});
  }
 }
}

