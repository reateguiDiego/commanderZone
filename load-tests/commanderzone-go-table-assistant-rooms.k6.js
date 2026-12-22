import http from 'k6/http';
import {check} from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go='http://web-api:8092';
function auth(n){const r=http.post(api+'/auth/login',JSON.stringify({email:'test0'+n+'@test.com',password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});if(r.status!==200)throw Error('login failed');return {headers:{Authorization:'Bearer '+r.json('token'),'Content-Type':'application/json'}};}
function canonical(x){if(Array.isArray(x))return x.map(canonical);if(x&&typeof x==='object')return Object.fromEntries(Object.keys(x).sort().map(k=>[k,canonical(x[k])]));return x;}
function normalize(x){if(Array.isArray(x))return x.map(normalize);if(x&&typeof x==='object')return Object.fromEntries(Object.keys(x).sort().filter(k=>!['createdAt','updatedAt','joinedAt','code','tableAssistantId','publicHandle'].includes(k)).map(k=>[k,k==='id'&&typeof x[k]==='string'&&/^[a-f0-9-]{36}$/.test(x[k])?'uuid':normalize(x[k])]));return x;}
function compare(a,b,label,strip=false){const aa=strip?normalize(a.json()):canonical(a.json()),bb=strip?normalize(b.json()):canonical(b.json());const eq=a.status===b.status&&JSON.stringify(aa)===JSON.stringify(bb);if(!eq){const diff=(a,b,p)=>{if(JSON.stringify(a)===JSON.stringify(b))return null;if(a&&b&&typeof a==='object'&&typeof b==='object'){for(const k of new Set([...Object.keys(a),...Object.keys(b)])){const d=diff(a[k],b[k],p+'.'+k);if(d)return d;}}return {p,a,b};};console.log(JSON.stringify({label,diff:diff(aa,bb,'')}).slice(0,2000));}check(b,{[label+' parity']:()=>eq,[label+' Go']:r=>r.headers['X-Cz-Backend']==='go'});}
export default function(){
 const owner=auth(1),guest=auth(2),ids=[];
 try{
  const path='/table-assistant/rooms';
  for(const payload of [{},{mode:'per-player-device',playerCount:2,players:[{name:' Grixis ',color:'grixis'},{name:'Verde',color:'green'}],initialLife:30,phasesEnabled:true,timerMode:'phase',timerDurationSeconds:120,activeTrackerIds:['poison','energy','monarch','storm'],deviceId:'phone',skipEliminatedPlayers:true},{mode:'invalid',playerCount:8,initialLife:-1,timerMode:'phase',players:[{name:'x'.repeat(60),color:'wrong'}],activeTrackerIds:['unknown']},{playerCount:'3',mode:'single-device',timerMode:'turn',timerDurationSeconds:'90'}]){
   const a=http.post(api+path,JSON.stringify(payload),owner),b=http.post(go+path,JSON.stringify(payload),owner);
   for(const r of [a,b])if(r.status===201)ids.push(r.json('tableAssistantRoom.id'));
   if(a.status!==201||b.status!==201)throw Error(a.body+' '+b.body);
   compare(a,b,'create '+JSON.stringify(payload),true);
   const id=b.json('tableAssistantRoom.id');
   compare(http.get(api+path+'/'+id,owner),http.get(go+path+'/'+id,owner),'owner read');
   compare(http.get(api+path+'/'+id,guest),http.get(go+path+'/'+id,guest),'guest direct link');
   const joined=http.post(api+path+'/'+id+'/join',JSON.stringify({deviceId:'guest'}),guest);
   check(joined,{'PHP join on Go room':r=>r.status===200&&r.json('tableAssistantRoom.state.participants').length===2});
   const action=http.post(api+path+'/'+id+'/actions',JSON.stringify({type:'life.changed',payload:{playerId:'player-1',delta:-1},clientActionId:'phase71-action'}),owner);
   check(action,{'PHP action on Go room':r=>r.status===200&&r.json('applied')===true});
   compare(http.get(api+path+'/'+id,owner),http.get(go+path+'/'+id,owner),'read after PHP mutation');
  }
  for(const playerCount of [1,0,2.5,'bad','02']){
   const payload=JSON.stringify({playerCount});compare(http.post(api+path,payload,owner),http.post(go+path,payload,owner),'invalid count '+playerCount);
  }
  compare(http.get(api+path+'/missing',owner),http.get(go+path+'/missing',owner),'missing');
 }catch(e){check(null,{execution:()=>false});throw e;}finally{for(const id of ids)http.del(api+'/rooms/'+id,null,owner);}
}
