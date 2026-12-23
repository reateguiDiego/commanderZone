import http from 'k6/http';
import { check } from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
export default function(){
 const api='http://api',go='http://web-api:8092';const login=http.post(api+'/auth/login',JSON.stringify({email:'test06@test.com',password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});const p={headers:{Authorization:`Bearer ${login.json('token')}`}};
 const off=http.post(go+'/me/offline',null,p);check(off,{'offline Go 204':r=>r.status===204&&r.headers['X-Cz-Backend']==='go'});
 const results=http.batch(Array.from({length:20},()=>['GET',go+'/friends/summary',null,p]));for(const r of results)check(r,{'concurrent activity Go 200':r=>r.status===200&&r.headers['X-Cz-Backend']==='go'});
 const anon=http.get(go+'/friends/summary');check(anon,{'unauthenticated denied':r=>r.status===401});
}
