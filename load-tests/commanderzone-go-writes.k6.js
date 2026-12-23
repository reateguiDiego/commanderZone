import http from 'k6/http';
import { check } from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go='http://web-api:8092';
function call(user,method,path,expected,body){ const res=http.request(method,go+path,body?JSON.stringify(body):null,{headers:{Authorization:`Bearer ${user.token}`,'Content-Type':'application/json'}});const direct=res.headers['X-Cz-Backend']==='go';const ok=check(res,{[`${method} ${path} ${expected}`]:r=>r.status===expected,[`${method} ${path} direct`]:()=>direct});if(!ok)throw Error(`${method} ${path}: ${res.status} ${res.body}`);return res.status===204?null:res.json();}
function login(n){const r=http.post(api+'/auth/login',JSON.stringify({email:`test0${n}@test.com`,password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});if(r.status!==200)throw Error('login failed');http.get(api+"/friends/summary",{headers:{Authorization:`Bearer ${r.json("token")}`}});return {token:r.json('token'),id:JSON.parse(encoding.b64decode(r.json('token').split('.')[1],'rawurl','s')).id};}
import encoding from 'k6/encoding';
export default function(){
 const a=login(4),b=login(5),recipient=login(1);
 // Isolated fixture pair; all mutations are reversed by the flow.
 const create=()=>call(a,'POST','/friends/requests',201,{userId:b.id}).friendship.id;
 let id=create();
 call(a,'POST','/friends/requests',409,{userId:b.id});
 call(a,'POST',`/friends/requests/${id}/accept`,404);
 call(a,'DELETE',`/friends/requests/${id}`,204);
 id=create();call(b,'POST',`/friends/requests/${id}/decline`,204);
 id=create();call(b,'POST',`/friends/requests/${id}/accept`,200);
 call(b,'POST',`/friends/requests/${id}/accept`,404);
 call(a,'DELETE',`/friends/${b.id}`,204);
 const msg='00000000-0000-4000-8000-00000000a003';
 call(a,'POST',`/messages/${msg}/read`,404);
 const first=call(recipient,'POST',`/messages/${msg}/read`,200);
 const second=call(recipient,'POST',`/messages/${msg}/read`,200);
 check(second,{'read timestamp stable':x=>x.message.readAt===first.message.readAt,'unread count stable':x=>x.unreadCount===first.unreadCount});
}

