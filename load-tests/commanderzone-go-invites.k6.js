import http from 'k6/http';
import { check } from 'k6';
import encoding from 'k6/encoding';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go='http://web-api:8092';
function canonical(x){if(Array.isArray(x))return x.map(canonical);if(x!==null&&typeof x==='object')return Object.fromEntries(Object.keys(x).sort().map(k=>[k,canonical(x[k])]));return x;}
function login(n){const r=http.post(api+'/auth/login',JSON.stringify({email:`test0${n}@test.com`,password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});if(r.status!==200)throw Error('login failed');const token=r.json('token');const user={id:JSON.parse(encoding.b64decode(token.split('.')[1],'rawurl','s')).id,params:{headers:{Authorization:`Bearer ${token}`,'Content-Type':'application/json'}}};http.get(api+'/friends/summary',user.params);return user;}
function call(user,method,path,expected,body){const res=http.request(method,go+path,body?JSON.stringify(body):null,user.params);const ok=check(res,{[`${method} ${path} status ${expected}`]:r=>r.status===expected,[`${method} ${path} Go`]:r=>r.headers['X-Cz-Backend']==='go'});if(!ok)throw Error(`${method} ${path}: ${res.status} ${res.body}`);return res.json();}
function parity(user,path){const a=http.get(api+path,user.params),b=http.get(go+path,user.params);const exact=a.status===200&&b.status===200&&JSON.stringify(canonical(a.json()))===JSON.stringify(canonical(b.json()));if(!exact)console.log(JSON.stringify({php:a.json(),go:b.json()}));check(b,{[`${path} parity`]:()=>exact,[`${path} Go`]:r=>r.headers['X-Cz-Backend']==='go'});return b.json();}
export default function(){
 const owner=login(1),friend=login(2),other=login(3);
 for(const deckId of [null,'2936cd27-dea3-aaaa-ca47-f653aecf8c72']){
  const created=http.post(api+'/rooms',JSON.stringify({name:'Go invitation parity fixture',visibility:'private',...(deckId?{deckId}:{})}),owner.params);if(created.status!==201)throw Error('room create '+created.status+' '+created.body);const room=created.json('room.id');
  try {
   const path=`/rooms/${room}/invites`;
   call(other,'GET',path,403);call(owner,'POST',path,403,{userId:other.id});call(owner,'POST',path,400,{userId:owner.id});
   const initial=call(owner,'POST',path,201,{userId:friend.id}).invite;
   const repeated=call(owner,'POST',path,201,{userId:friend.id}).invite;
   check(repeated,{'repeat uses same invite':x=>x.id===initial.id});
   const sent=parity(owner,path);const incoming=parity(friend,'/rooms/invites/incoming');
   check(sent,{'exactly one pending invite':x=>x.data.length===1});check(incoming,{'recipient receives invitation':x=>x.data.some(i=>i.id===initial.id)});
  }finally{const removed=http.del(api+'/rooms/'+room,null,owner.params);check(removed,{'fixture room removed':x=>x.status===204});}
 }
}
