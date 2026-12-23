import http from 'k6/http';
import {check} from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go='http://web-api:8092';
function auth(n){const r=http.post(api+'/auth/login',JSON.stringify({email:'test0'+n+'@test.com',password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});if(r.status!==200)throw Error('login failed');return {headers:{Authorization:'Bearer '+r.json('token'),'Content-Type':'application/json'}};}
function canonical(x){if(Array.isArray(x))return x.map(canonical);if(x&&typeof x==='object')return Object.fromEntries(Object.keys(x).sort().filter(k=>!['createdAt','updatedAt','joinedAt','startedAt','code','tableAssistantId','publicHandle'].includes(k)).map(k=>[k,k==='id'&&typeof x[k]==='string'&&/^[a-f0-9-]{36}$/.test(x[k])?'uuid':canonical(x[k])]));return x;}
export default function(){
 const owner=auth(1),guest=auth(2),outsider=auth(3),ids=[];
 try{
  for(const mode of ['single-device','per-player-device']){
   const payload={mode,playerCount:4,phasesEnabled:true,timerMode:'turn',timerDurationSeconds:120,activeTrackerIds:['commander-damage','poison','commander-tax','energy','experience','monarch','initiative','storm']};
   const a=http.post(api+'/table-assistant/rooms',JSON.stringify(payload),owner),b=http.post(go+'/table-assistant/rooms',JSON.stringify(payload),owner);
   if(a.status!==201||b.status!==201)throw Error(a.body+' '+b.body);
   const aid=a.json('tableAssistantRoom.id'),bid=b.json('tableAssistantRoom.id');ids.push(aid,bid);
   const pa='/table-assistant/rooms/'+aid,pb='/table-assistant/rooms/'+bid;
   if(http.post(api+pa+'/join','{}',guest).status!==200||http.post(go+pb+'/join','{}',guest).status!==200)throw Error('join failed');
   let n=0;
   function action(type,payload={},actor=owner,status=200,actionId){
    const body=JSON.stringify({type,payload,clientActionId:actionId||'p75-'+(++n)});
    const ra=http.post(api+pa+'/actions',body,actor),rb=http.post(go+pb+'/actions',body,actor);
    const aa=canonical(ra.json()),bb=canonical(rb.json());
    const same=JSON.stringify(aa)===JSON.stringify(bb);
    if(!same)console.log(JSON.stringify({type,php:aa,go:bb}).slice(0,2000));
    check(rb,{[mode+' '+type+' status']:r=>r.status===status&&ra.status===status,[mode+' '+type+' parity']:()=>same,[mode+' '+type+' Go']:r=>r.headers['X-Cz-Backend']==='go'});
    if(rb.status!==status)throw Error(rb.body);
    return rb;
   }
   action('timer.started',{durationSeconds:120});
   const eliminated=action('life.changed',{playerId:'player-1',delta:-40});
   check(eliminated,{'active elimination advances turn':r=>r.json('tableAssistantRoom.state.turn.activePlayerId')==='player-2'&&r.json('tableAssistantRoom.state.timer.status')==='idle'});
   action('life.set',{playerId:'player-1',life:15});
   action('life.changed',{playerId:'player-1',delta:-1},guest,mode==='single-device'?200:422);
   action('life.changed',{playerId:'player-2',delta:-2},guest);
   action('life.changed',{playerId:'player-2',delta:'bad'},owner,422);
   action('life.changed',{playerId:'missing',delta:1},owner,422);
   action('life.changed',{playerId:'player-1',delta:1},outsider,422);
   action('commander-damage.changed',{targetPlayerId:'player-2',sourcePlayerId:'player-1',delta:21},guest);
   const damage=action('commander-damage.changed',{targetPlayerId:'player-2',sourcePlayerId:'player-1',delta:-30},guest);
   check(damage,{'damage floor':r=>r.json('tableAssistantRoom.state.commanderDamage')['player-2']['player-1']===0});
   action('commander-damage.changed',{targetPlayerId:'player-2',sourcePlayerId:'player-2',delta:1},owner,422);
   for(const trackerId of ['poison','commander-tax','energy','experience'])action('tracker.changed',{trackerId,playerId:'player-2',value:5},guest);
   for(const trackerId of ['monarch','initiative','storm'])action('tracker.changed',{trackerId,value:2});
   action('tracker.changed',{trackerId:'storm',value:3},guest,mode==='single-device'?200:422);
   action('tracker.changed',{trackerId:'not-active',value:1},owner,422);
   action('tracker.changed',{trackerId:'poison',playerId:'player-2',value:-1},guest);
   action('player.elimination.changed',{playerId:'player-2',eliminated:true},guest);
   action('player.elimination.changed',{playerId:'player-2',eliminated:false},guest);
   const first=action('life.changed',{playerId:'player-2',delta:1},guest,200,'repeat');
   const replay=action('life.changed',{playerId:'player-2',delta:1},guest,200,'repeat');
   check(replay,{'duplicate stable':r=>r.json('applied')===false&&r.json('tableAssistantRoom.version')===first.json('tableAssistantRoom.version')});
   const before=http.get(go+pb,owner).json('tableAssistantRoom');
   const responses=http.batch(Array.from({length:5},(_,i)=>['POST',go+pb+'/actions',JSON.stringify({type:'life.changed',payload:{playerId:'player-2',delta:1},clientActionId:'parallel-'+i}),guest]));
   check(responses,{'all parallel applied':rs=>rs.every(r=>r.status===200&&r.json('applied')&&r.headers['X-Cz-Backend']==='go')});
   const final=http.get(go+pb,owner);
   check(final,{'parallel increments preserved':r=>r.json('tableAssistantRoom.state.players')[1].life===before.state.players[1].life+5&&r.json('tableAssistantRoom.version')===before.version+5});
  }
 }catch(e){check(null,{execution:()=>false});throw e;}finally{for(const id of ids)http.del(api+'/rooms/'+id,null,owner);}
}
