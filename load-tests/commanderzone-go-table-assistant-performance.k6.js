import http from 'k6/http';
import {check,sleep} from 'k6';
import {Trend} from 'k6/metrics';
const go='http://web-api:8092',php='http://api';
const target=__ENV.BACKEND==='php'?php:go;
const backend=__ENV.BACKEND||'go';
const users=Number(__ENV.VUS||10),duration=__ENV.DURATION||'30s';
const actionMs=new Trend('assistant_action_ms',true);
export const options={scenarios:{actions:{executor:'constant-vus',vus:users,duration}},thresholds:{checks:['rate==1'],assistant_action_ms:['p(95)<500']}};
export function setup(){
 const fixtures=[];
 for(let i=0;i<users;i++){
  const n=1+i%5;
  const login=http.post(php+'/auth/login',JSON.stringify({email:'test0'+n+'@test.com',password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});
  if(login.status!==200)throw Error('login failed');
  const headers={Authorization:'Bearer '+login.json('token'),'Content-Type':'application/json'};
  const r=http.post(target+'/table-assistant/rooms',JSON.stringify({mode:'single-device',playerCount:4,activeTrackerIds:['poison','storm']}),{headers});
  if(r.status!==201)throw Error(r.body);
  fixtures.push({id:r.json('tableAssistantRoom.id'),headers});
 }
 return fixtures;
}
export default function(fixtures){
 const f=fixtures[__VU-1];
 const r=http.post(target+'/table-assistant/rooms/'+f.id+'/actions',JSON.stringify({type:'life.changed',payload:{playerId:'player-1',delta:1},clientActionId:'perf-'+__VU+'-'+__ITER}),{headers:f.headers});
 actionMs.add(r.timings.duration);
 check(r,{'action applied':r=>r.status===200&&r.json('applied')===true,'expected backend':r=>backend==='php'||r.headers['X-Cz-Backend']==='go','version advanced':r=>r.json('tableAssistantRoom.version')===__ITER+2});
 sleep(0.25);
}
export function teardown(fixtures){for(const f of fixtures)http.del(go+'/rooms/'+f.id,null,{headers:f.headers});}
