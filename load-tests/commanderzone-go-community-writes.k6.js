import http from 'k6/http';
import {check} from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go='http://web-api:8092';
function auth(n){const r=http.post(api+'/auth/login',JSON.stringify({email:'test0'+n+'@test.com',password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});if(r.status!==200)throw Error('login failed');return {headers:{Authorization:'Bearer '+r.json('token'),'Content-Type':'application/json'}};}
function assert(r,status,label,backend=true){check(r,{[label+' status']:r=>r.status===status,[label+' backend']:r=>!backend||r.headers['X-Cz-Backend']==='go'});if(r.status!==status)throw Error(label+' '+r.body);}
function canonical(x){if(Array.isArray(x))return x.map(canonical);if(x&&typeof x==='object')return Object.fromEntries(Object.keys(x).sort().map(k=>[k,canonical(x[k])]));return x;}
function copyShape(d){const out={...d};delete out.id;delete out.slug;out.cards=out.cards.map(({id,...line})=>line).sort((a,b)=>a.section.localeCompare(b.section)||a.card.scryfallId.localeCompare(b.card.scryfallId));return canonical(out);}
export default function(){
 const owner=auth(1),viewer=auth(2),other=auth(3),created=[],copies=[];
 const name='P65-'+Date.now();
 const post=(host,path,p,body={})=>http.post(host+path,JSON.stringify(body),p);
 try{
  for(const [visibility,valid] of [['public',true],['private',true],['public',false]]){
   const made=post(api,'/decks',owner,{name,visibility});const id=made.json('deck.id');
   if(!id)throw Error(made.body);created.push(id);
   if(!valid)continue;
   for(const [scryfallId,quantity,section] of [['0f16252d-0692-43f6-b980-ed9a6d937637',1,'commander'],['0563dcbc-59da-468a-97ed-37cd5e36d14a',99,'main']]){
    if(post(api,'/decks/'+id+'/cards',owner,{scryfallId,quantity,section}).status!==201)throw Error('card fixture failed');
   }
   if(!post(api,'/decks/'+id+'/validate-commander',owner).json('valid'))throw Error('invalid fixture');
  }
  const id=created[0],path='/community/decks/'+id,slug=http.get(api+path).json('deck.publicSlug');
  const list='/community/decks?q='+encodeURIComponent(name),profile='/community/users/test01?q='+encodeURIComponent(name);
  const counters=()=>[http.get(api+list).json('decks').find(x=>x.id===id),http.get(api+profile).json('decks').find(x=>x.id===id)];
  const before=counters();check(before,{'cache primed':a=>a.every(x=>x.likes===0&&x.copies===0)});
  for(const action of ['like','copy']){
   assert(post(go,path+'/'+action,owner),409,'owner '+action);
   assert(post(go,path+'/'+action,{}),401,'anonymous '+action,false);
   for(const denied of created.slice(1))assert(post(go,'/community/decks/'+denied+'/'+action,viewer),404,'visibility '+action);
  }
  let r=post(go,'/community/decks/'+slug+'/like',viewer);assert(r,200,'like via slug');
  check(r,{'first like':r=>r.json('deck.likes')===1&&r.json('deck.likedByViewer')===true});
  check(counters(),{'PHP cache refreshed after like':a=>a.every(x=>x.likes===1)});
  r=post(go,path+'/like',viewer);assert(r,200,'unlike');
  check(r,{'unlike count':r=>r.json('deck.likes')===0&&r.json('deck.likedByViewer')===false});
  const concurrent=http.batch([['POST',go+path+'/like','{}',viewer],['POST',go+path+'/like','{}',other]]);
  check(concurrent,{'concurrent distinct likes':a=>a.every(r=>r.status===200&&r.headers['X-Cz-Backend']==='go')});
  check(http.get(go+path,viewer),{'two likes durable':r=>r.json('deck.likes')===2&&r.json('deck.likedByViewer')===true});
  const replay=http.batch([['POST',go+path+'/like','{}',viewer],['POST',go+path+'/like','{}',viewer]]);
  check(replay,{'concurrent same user toggles':a=>a.every(r=>r.status===200)});
  check(http.get(go+path,viewer),{'same user counter consistent':r=>r.json('deck.likes')===2&&r.json('deck.likedByViewer')===true});
  assert(post(go,path+'/copy?lang=invalid',viewer),400,'invalid copy language');
  const a=post(api,path+'/copy?lang=es',viewer);assert(a,201,'PHP copy',false);copies.push([a.json('deck.id'),viewer]);
  // Prime legacy cache after PHP mutation before Go increments.
  counters();
  const b=post(go,path+'/copy?lang=es',other);assert(b,201,'Go copy');copies.push([b.json('deck.id'),other]);
  check(b,{'copy parity':r=>JSON.stringify(copyShape(r.json('deck')))===JSON.stringify(copyShape(a.json('deck'))),'copy count':r=>r.json('source.copies')===2,'private copy':r=>r.json('deck.visibility')==='private'&&r.json('deck.valid')===true&&r.json('deck.creatorUserId')===http.get(go+path).json('deck.creatorUserId')});
  assert(http.get(go+'/community/decks/'+copies[1][0]),404,'copy not public');
  check(http.get(go+'/decks/'+copies[1][0],other),{'copy belongs to viewer':r=>r.status===200&&r.json('deck.cards').length===2});
  check(counters(),{'PHP cache refreshed after copy':a=>a.every(x=>x.copies===2&&x.likes===2)});
  const parallel=http.batch([['POST',go+path+'/copy','{}',viewer],['POST',go+path+'/copy','{}',other]]);
  for(let i=0;i<parallel.length;i++){const res=parallel[i];if(res.status===201)copies.push([res.json('deck.id'),i===0?viewer:other]);assert(res,201,'parallel copy '+i);}
  check(http.get(go+path),{'concurrent copy count':r=>r.json('deck.copies')===4});
 }catch(e){check(null,{execution:()=>false});throw e;}finally{for(const [id,p] of copies)http.del(api+'/decks/'+id,null,p);for(const id of created)http.del(api+'/decks/'+id,null,owner);}
}
