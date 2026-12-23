import http from 'k6/http';
import {check} from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go='http://web-api:8092';
function auth(n){const r=http.post(api+'/auth/login',JSON.stringify({email:'test0'+n+'@test.com',password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});if(r.status!==200)throw Error('login failed');return {headers:{Authorization:'Bearer '+r.json('token'),'Content-Type':'application/json'}};}
function assert(r,status,label,backend=true){check(r,{[label+' status']:r=>r.status===status,[label+' backend']:r=>!backend||r.headers['X-Cz-Backend']==='go'});if(r.status!==status)throw Error(label+' '+r.body);}
export default function(){
 const owner=auth(1),a=auth(2),b=auth(3),outsider=auth(4);
 let id;
 const post=(path,p,body={})=>http.post(go+path,JSON.stringify(body),p);
 try{
  const created=post('/table-assistant/rooms',owner,{mode:'per-player-device',playerCount:4});
  assert(created,201,'create');
  id=created.json('tableAssistantRoom.id');
  const path='/table-assistant/rooms/'+id;
  assert(post(path+'/join',a),200,'join a');
  assert(post(path+'/join',b),200,'join b');
  const assign=(participantId,playerId,clientActionId,p=owner)=>post(path+'/actions',p,{type:'participant.assigned',payload:{participantId,playerId},clientActionId});
  assert(assign('participant-2','player-3','guest',a),422,'guest no assign');
  assert(assign('participant-2','player-3','outsider',outsider),422,'outsider no assign');
  assert(assign('missing','player-3','missing-p'),422,'unknown participant');
  assert(assign('participant-2','missing','missing-player'),422,'unknown player');
  const r=assign('participant-2','player-3','transfer');
  assert(r,200,'transfer occupied');
  check(r,{'version increment':r=>r.json('tableAssistantRoom.version')===4&&r.json('applied')===true,'assignment transferred':r=>r.json('tableAssistantRoom.state.players')[2].assignedParticipantId==='participant-2'&&r.json('tableAssistantRoom.state.players')[1].assignedParticipantId===null,'old participant removed':r=>r.json('tableAssistantRoom.state.participants')[2].assignedPlayerId===null,'log actor':r=>r.json('tableAssistantRoom.state.actionLog')[0].actorParticipantId==='participant-host'});
  const replay=assign('participant-2','player-3','transfer');assert(replay,200,'replay');
  check(replay,{'replay did not advance':r=>r.json('applied')===false&&r.json('tableAssistantRoom.version')===4&&r.json('tableAssistantRoom.state.actionLog').length===1});
  const life=(p,playerId,clientActionId)=>http.post(api+path+'/actions',JSON.stringify({type:'life.changed',payload:{playerId,delta:-1},clientActionId}),p);
  assert(life(b,'player-3','old-denied'),422,'displaced denied',false);
  assert(life(a,'player-2','old-position'),422,'old position denied',false);
  assert(life(a,'player-3','new-position'),200,'new position allowed',false);
  const responses=http.batch([['POST',go+path+'/actions',JSON.stringify({type:'participant.assigned',payload:{participantId:'participant-3',playerId:'player-4'},clientActionId:'parallel'}),owner],['POST',go+path+'/actions',JSON.stringify({type:'participant.assigned',payload:{participantId:'participant-3',playerId:'player-4'},clientActionId:'parallel'}),owner]]);
  check(responses,{'concurrent duplicate once':a=>a.every(r=>r.status===200&&r.headers['X-Cz-Backend']==='go')&&a.filter(r=>r.json('applied')).length===1});
  const final=http.get(go+path,owner);
  check(final,{'final version':r=>r.json('tableAssistantRoom.version')===6,'assignment persisted':r=>r.json('tableAssistantRoom.state.players')[3].assignedParticipantId==='participant-3'});
 }catch(e){check(null,{execution:()=>false});throw e;}finally{if(id)http.del(api+'/rooms/'+id,null,owner);}
}
