import http from 'k6/http';
import {check} from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go='http://web-api:8092';
function auth(n){const r=http.post(api+'/auth/login',JSON.stringify({email:'test0'+n+'@test.com',password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});if(r.status!==200)throw Error('login failed');return {headers:{Authorization:'Bearer '+r.json('token'),'Content-Type':'application/json'}};}
function assert(r,status,label){check(r,{[label+' status']:r=>r.status===status,[label+' Go']:r=>r.headers['X-Cz-Backend']==='go'});if(r.status!==status)throw Error(label+' '+r.body);}
function canon(x){if(Array.isArray(x))return x.map(canon);if(x&&typeof x==='object')return Object.fromEntries(Object.keys(x).sort().map(k=>[k,canon(x[k])]));return x;}
export default function(){
 const owner=auth(1),a=auth(2),b=auth(3),c=auth(4),d=auth(5),rooms=[];
 const post=(path,p,body={})=>http.post(go+path,JSON.stringify(body),p);
 try{
  for(const mode of ['single-device','per-player-device']){
   const created=post('/table-assistant/rooms',owner,{mode,playerCount:4,initialLife:30,activeTrackerIds:['poison','monarch'],timerMode:'turn',timerDurationSeconds:90});
   assert(created,201,'create '+mode);
   const id=created.json('tableAssistantRoom.id');rooms.push(id);
   const path='/table-assistant/rooms/'+id;
   const joined=post(path+'/join',a,{deviceId:' phone-a '});
   assert(joined,200,'join '+mode);check(joined,{'join version':r=>r.json('tableAssistantRoom.version')===2,'linked membership':r=>r.json('tableAssistantRoom.room.players').length===2,'participant assigned':r=>r.json('tableAssistantRoom.state.participants')[1].assignedPlayerId===(mode==='per-player-device'?'player-2':null),'device trimmed':r=>r.json('tableAssistantRoom.state.participants')[1].deviceId==='phone-a'});
   const reconnect=post(path+'/join',a,{deviceId:'phone-b'});
   assert(reconnect,200,'reconnect '+mode);check(reconnect,{'no duplicate membership':r=>r.json('tableAssistantRoom.room.players').length===2&&r.json('tableAssistantRoom.state.participants').length===2,'reconnect version and device':r=>r.json('tableAssistantRoom.version')===3&&r.json('tableAssistantRoom.state.participants')[1].deviceId==='phone-b'});
   const parallel=http.batch([['POST',go+path+'/join','{}',b],['POST',go+path+'/join','{}',c]]);
   parallel.forEach((r,i)=>assert(r,200,'parallel '+i));
   let state=http.get(go+path,owner).json('tableAssistantRoom');
   check(state,{'four memberships and participants':s=>s.room.players.length===4&&s.state.participants.length===4,'versions serialized':s=>s.version===5,'configuration preserved':s=>s.state.settings.initialLife===30&&s.state.timer.durationSeconds===90});
   assert(post(path+'/join',d),409,'full room');
   const legacy=http.get(api+path,owner),current=http.get(go+path,owner);
   const aa=canon(legacy.json()),bb=canon(current.json()); for(const v of [aa,bb])v.tableAssistantRoom.room.players.sort((a,b)=>a.id.localeCompare(b.id)); const diff=(a,b,p)=>{if(JSON.stringify(a)===JSON.stringify(b))return null;if(a&&b&&typeof a==='object'&&typeof b==='object'){for(const k of new Set([...Object.keys(a),...Object.keys(b)])){const d=diff(a[k],b[k],p+'.'+k);if(d)return d;}}return {p,a,b};}; if(JSON.stringify(aa)!==JSON.stringify(bb))console.log(JSON.stringify(diff(aa,bb,''))); check(current,{'PHP read parity':r=>JSON.stringify(aa)===JSON.stringify(bb)});
   const action=http.post(api+path+'/actions',JSON.stringify({type:'life.changed',payload:{playerId:'player-1',delta:-2},clientActionId:'phase72-life'}),owner);
   check(action,{'PHP action compatible':r=>r.status===200&&r.json('tableAssistantRoom.version')===6&&r.json('tableAssistantRoom.state.players')[0].life===28});
  }
  assert(post('/table-assistant/rooms/missing/join',a),404,'missing');
 }catch(e){check(null,{execution:()=>false});throw e;}finally{for(const id of rooms)http.del(api+'/rooms/'+id,null,owner);}
}
