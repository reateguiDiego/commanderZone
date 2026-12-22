import http from 'k6/http';
import {check} from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go='http://web-api:8092';
function auth(n){const r=http.post(api+'/auth/login',JSON.stringify({email:'test0'+n+'@test.com',password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});if(r.status!==200)throw Error('login failed');return {headers:{Authorization:'Bearer '+r.json('token'),'Content-Type':'application/json'}};}
function canonical(x){if(Array.isArray(x))return x.map(canonical);if(x&&typeof x==='object')return Object.fromEntries(Object.keys(x).sort().filter(k=>!['createdAt','updatedAt','joinedAt','startedAt','code','tableAssistantId','publicHandle'].includes(k)).map(k=>[k,k==='id'&&typeof x[k]==='string'&&/^[a-f0-9-]{36}$/.test(x[k])?'uuid':canonical(x[k])]));return x;}
export default function(){
 const owner=auth(1),guest=auth(2),ids=[];
 try{
  for(const mode of ['single-device','per-player-device']){
   const payload={mode,playerCount:4,phasesEnabled:true,timerMode:'phase',timerDurationSeconds:120};
   const a=http.post(api+'/table-assistant/rooms',JSON.stringify(payload),owner),b=http.post(go+'/table-assistant/rooms',JSON.stringify(payload),owner);
   if(a.status!==201||b.status!==201)throw Error(a.body+' '+b.body);
   const aid=a.json('tableAssistantRoom.id'),bid=b.json('tableAssistantRoom.id');ids.push(aid,bid);
   const pa='/table-assistant/rooms/'+aid,pb='/table-assistant/rooms/'+bid;
   if(http.post(api+pa+'/join','{}',guest).status!==200||http.post(go+pb+'/join','{}',guest).status!==200)throw Error('join failed');
   let n=0;
   function action(type,payload={},actor=owner,status=200,legacyOnly=false,actionId){
    const body=JSON.stringify({type,payload,clientActionId:actionId||'p74-'+(++n)});
    const ra=http.post(api+pa+'/actions',body,actor),rb=http.post((legacyOnly?api:go)+pb+'/actions',body,actor);
    const aa=canonical(ra.json()),bb=canonical(rb.json());
    const same=JSON.stringify(aa)===JSON.stringify(bb);
    if(!same)console.log(JSON.stringify({type,php:aa,go:bb}).slice(0,2000));
    check(rb,{[mode+' '+type+' status']:r=>r.status===status&&ra.status===status,[mode+' '+type+' parity']:()=>same,[mode+' '+type+' backend']:r=>legacyOnly||r.headers['X-Cz-Backend']==='go'});
    if(rb.status!==status)throw Error(rb.body);
    return rb;
   }
   action('timer.started',{durationSeconds:120});
   action('timer.paused',{remainingSeconds:89});
   action('timer.resumed',{remainingSeconds:89});
   const reset=action('timer.reset');
   check(reset,{'timer reset':r=>r.json('tableAssistantRoom.state.timer.status')==='idle'&&r.json('tableAssistantRoom.state.timer.remainingSeconds')===120});
   action('timer.started',{durationSeconds:'bad'},owner,422);
   action('timer.started',{durationSeconds:60},guest,mode==='single-device'?200:422);
   action('phase.passed',{},guest,mode==='single-device'?200:422);
   action('turn.reverted',{activePlayerId:'player-1',number:1});
   for(let i=0;i<7;i++)action('phase.passed');
   action('turn.reverted',{activePlayerId:'player-1',number:1});
   action('life.changed',{playerId:'player-2',delta:-40},owner,200,true);
   const skipped=action('turn.passed');
   check(skipped,{'skip eliminated':r=>r.json('tableAssistantRoom.state.turn.activePlayerId')==='player-3'});
   action('turn.passed');
   const round=action('turn.passed');
   check(round,{'round increment':r=>r.json('tableAssistantRoom.state.turn.number')===2&&r.json('tableAssistantRoom.state.turn.activePlayerId')==='player-1'});
   const first=action('turn.reverted',{activePlayerId:'player-4',number:5},owner,200,false,'repeat');
   const repeat=action('turn.reverted',{activePlayerId:'player-4',number:5},owner,200,false,'repeat');
   check(repeat,{'duplicate stable':r=>r.json('applied')===false&&r.json('tableAssistantRoom.version')===first.json('tableAssistantRoom.version')});
   action('turn.reverted',{activePlayerId:'missing',number:1},owner,422);
  }
  const created=http.post(go+'/table-assistant/rooms','{}',owner);const id=created.json('tableAssistantRoom.id');ids.push(id);
  for(const type of ['timer.reset','phase.passed']){
   const r=http.post(go+'/table-assistant/rooms/'+id+'/actions',JSON.stringify({type}),owner);
   check(r,{[type+' disabled']:r=>r.status===422&&r.headers['X-Cz-Backend']==='go'});
  }
 }catch(e){check(null,{execution:()=>false});throw e;}finally{for(const id of ids)http.del(api+'/rooms/'+id,null,owner);}
}
