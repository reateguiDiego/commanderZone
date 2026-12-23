import http from 'k6/http';
import {check} from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go='http://web-api:8092';
function auth(n){const r=http.post(api+'/auth/login',JSON.stringify({email:'test0'+n+'@test.com',password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});if(r.status!==200)throw Error('login failed');return {headers:{Authorization:'Bearer '+r.json('token'),'Content-Type':'application/json'}};}
function canon(x){if(Array.isArray(x))return x.map(canon);if(x&&typeof x==='object')return Object.fromEntries(Object.keys(x).sort().filter(k=>!['createdAt','updatedAt','joinedAt','startedAt','code','tableAssistantId','publicHandle'].includes(k)).map(k=>[k,k==='id'&&typeof x[k]==='string'&&/^[a-f0-9-]{36}$/.test(x[k])?'uuid':canon(x[k])]));return x;}
export default function(){
 const owner=auth(1),guest=auth(2),ids=[];
 try{
  const payload={mode:'per-player-device',playerCount:4,initialLife:35,phasesEnabled:true,timerMode:'phase',timerDurationSeconds:120,activeTrackerIds:['commander-damage','poison','storm']};
  const a=http.post(api+'/table-assistant/rooms',JSON.stringify(payload),owner),b=http.post(go+'/table-assistant/rooms',JSON.stringify(payload),owner);
  if(a.status!==201||b.status!==201)throw Error(a.body+' '+b.body);
  const aid=a.json('tableAssistantRoom.id'),bid=b.json('tableAssistantRoom.id');ids.push(aid,bid);
  const pa='/table-assistant/rooms/'+aid,pb='/table-assistant/rooms/'+bid;
  if(http.post(api+pa+'/join','{}',guest).status!==200||http.post(go+pb+'/join','{}',guest).status!==200)throw Error('join failed');
  let n=0;
  function action(type,payload={},actor=owner,status=200,actionId){
   const body=JSON.stringify({type,payload,clientActionId:actionId||'p77-'+(++n)});
   const ra=http.post(api+pa+'/actions',body,actor),rb=http.post(go+pb+'/actions',body,actor);
   const aa=canon(ra.json()),bb=canon(rb.json());
   const same=JSON.stringify(aa)===JSON.stringify(bb);
   if(!same)console.log(JSON.stringify({type,php:aa,go:bb}).slice(0,2000));
   check(rb,{[type+' status']:r=>r.status===status&&ra.status===status,[type+' parity']:()=>same,[type+' Go']:r=>r.headers['X-Cz-Backend']==='go'});
   if(rb.status!==status)throw Error(rb.body);
   return rb;
  }
  action('life.changed',{playerId:'player-1',delta:-35});
  action('tracker.changed',{trackerId:'poison',playerId:'player-2',value:8},guest);
  action('tracker.changed',{trackerId:'storm',value:5});
  action('commander-damage.changed',{targetPlayerId:'player-2',sourcePlayerId:'player-1',delta:17});
  action('timer.started',{durationSeconds:80});
  action('game.reset',{},guest,422);
  const reset=action('game.reset',{turnOrder:['player-3','player-1','player-4','player-2'],seatOrder:['player-2','player-1','player-3','player-4']},owner,200,'reset-1');
  check(reset,{'life and elimination reset':r=>r.json('tableAssistantRoom.state.players').every(p=>p.life===35&&!p.eliminated),'turn reset':r=>r.json('tableAssistantRoom.state.turn.activePlayerId')==='player-3'&&r.json('tableAssistantRoom.state.turn.number')===1,'timer reset':r=>r.json('tableAssistantRoom.state.timer.status')==='idle'&&r.json('tableAssistantRoom.state.timer.remainingSeconds')===80,'log reset':r=>r.json('tableAssistantRoom.state.actionLog').length===1,'participant retained':r=>r.json('tableAssistantRoom.state.participants').length===2,'damage reset':r=>Object.values(r.json('tableAssistantRoom.state.commanderDamage')).every(x=>Object.values(x).every(v=>v===0))});
  const replay=action('game.reset',{},owner,200,'reset-1');
  check(replay,{'reset replay stable':r=>r.json('applied')===false&&r.json('tableAssistantRoom.version')===reset.json('tableAssistantRoom.version')});
  action('game.reset',{turnOrder:['player-1','player-1','player-2','player-3'],seatOrder:['missing']});
  action('unknown.action',{},owner,422);
  const left=http.post(go+'/rooms/'+bid+'/leave','{}',guest);
  check(left,{'guest leave':r=>r.status===200&&r.json('roomDeleted')===false});
  const read=http.get(go+pb,owner);
  check(read,{'participant disconnected':r=>r.json('tableAssistantRoom.state.participants')[1].connected===false&&r.json('tableAssistantRoom.state.players')[1].assignedParticipantId===null});
  const denied=http.post(go+pb+'/actions',JSON.stringify({type:'life.changed',payload:{playerId:'player-2',delta:1}}),guest);
  check(denied,{'former participant cannot edit':r=>r.status===422});
  const rejoin=http.post(go+pb+'/join','{}',guest);
  check(rejoin,{'rejoin restores participant':r=>r.status===200&&r.json('tableAssistantRoom.state.participants').length===2&&r.json('tableAssistantRoom.state.participants')[1].connected===true});
  const closed=http.post(go+'/rooms/'+bid+'/leave','{}',owner);
  check(closed,{'owner closes room':r=>r.status===200&&r.json('roomDeleted')===true});
  check(http.get(go+pb,guest),{'closed room unavailable':r=>r.status===404&&r.headers['X-Cz-Backend']==='go'});
  ids.pop();
 }catch(e){check(null,{execution:()=>false});throw e;}finally{for(const id of ids)http.del(api+'/rooms/'+id,null,owner);}
}
