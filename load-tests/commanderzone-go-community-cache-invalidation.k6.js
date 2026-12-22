import http from 'k6/http';
import {check} from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go='http://web-api:8092';
function auth(n){const r=http.post(api+'/auth/login',JSON.stringify({email:'test0'+n+'@test.com',password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});if(r.status!==200)throw Error('login failed');return {headers:{Authorization:'Bearer '+r.json('token'),'Content-Type':'application/json'}};}
function expect(r,label,status,cache){check(r,{[label+' status']:r=>r.status===status,[label+' Go']:r=>r.headers['X-Cz-Backend']==='go',[label+' cache']:r=>cache===undefined||r.headers['X-Cz-Cache']===cache});if(r.status!==status)throw Error(label+' '+r.body);}
export default function(){
 const owner=auth(1),viewer=auth(2),name='P67-'+Date.now();
 const req=(host,path,p,body={})=>http.post(host+path,JSON.stringify(body),p);
 let id;
 try{
  const path='/community/decks?q='+encodeURIComponent(name),profile='/community/users/test01?q='+encodeURIComponent(name);
  for(const p of [path,profile]){expect(http.get(go+p),'cold '+p,200,'miss');expect(http.get(go+p),'warm '+p,200,'hit');}
  const create=req(api,'/decks',owner,{name,visibility:'public'});id=create.json('deck.id');if(!id)throw Error(create.body);
  for(const [scryfallId,quantity,section] of [['0f16252d-0692-43f6-b980-ed9a6d937637',1,'commander'],['0563dcbc-59da-468a-97ed-37cd5e36d14a',99,'main']]){
   const r=req(api,'/decks/'+id+'/cards',owner,{scryfallId,quantity,section});if(r.status!==201)throw Error(r.body);
  }
  if(!req(api,'/decks/'+id+'/validate-commander',owner).json('valid'))throw Error('invalid fixture');
  function cachedDeck(p,label,fn){const r=http.get(go+p);expect(r,label,200,'miss');check(r,{[label+' value']:r=>fn(r.json('decks').find(x=>x.id===id))});expect(http.get(go+p),label+' warm',200,'hit');}
  for(const p of [path,profile])cachedDeck(p,'PHP create invalidation '+p,d=>d&&d.likes===0&&d.bracket===null);
  const unrelated='/community/users/test03?q='+encodeURIComponent(name);
  expect(http.get(go+unrelated),'unrelated cold',200,'miss');
  expect(http.get(go+unrelated),'unrelated warm',200,'hit');
  const analysis=http.get(go+'/decks/'+id+'/analysis?view=bracket',owner);expect(analysis,'analysis',200);
  for(const p of [path,profile])cachedDeck(p,'analysis invalidation '+p,d=>d&&d.bracket?.bracket===analysis.json('bracket.bracket'));
  expect(http.get(go+unrelated),'unrelated after analysis',200,'hit');
  const like=req(go,'/community/decks/'+id+'/like',viewer);expect(like,'Go like',200);
  for(const p of [path,profile])cachedDeck(p,'Go like invalidation '+p,d=>d?.likes===1);
  expect(http.get(go+unrelated),'unrelated after like',200,'hit');
  check(http.get(go+'/community/decks/'+id,viewer),{'viewer liked':r=>r.json('deck.likedByViewer')===true&&!r.headers['X-Cz-Cache']});
  check(http.get(go+'/community/decks/'+id),{'anonymous unliked':r=>r.json('deck.likedByViewer')===false&&!r.headers['X-Cz-Cache']});
  req(api,'/community/decks/'+id+'/like',viewer);
  for(const p of [path,profile])cachedDeck(p,'PHP like invalidation '+p,d=>d?.likes===0);
  const patch=http.patch(go+'/decks/'+id,JSON.stringify({visibility:'private'}),owner);expect(patch,'Go private',200);
  for(const p of [path,profile])cachedDeck(p,'private invalidation '+p,d=>!d);
  const top='/community/top-cards?type=artifact&colors=C&lang=ja';
  const batch=http.batch(Array.from({length:6},()=>['GET',go+top]));
  check(batch,{'concurrent same response':a=>a.every(r=>r.status===200&&r.body===a[0].body)});
  expect(http.get(go+top),'top warm',200,'hit');
  expect(http.get(go+'/community/decks?q='+encodeURIComponent(name)+'&lang=en'),'explicit language cold',200,'miss');
  expect(http.get(go+'/community/decks?q='+encodeURIComponent(name)+'&lang=en'),'explicit language warm',200,'hit');
 }catch(e){check(null,{execution:()=>false});throw e;}finally{if(id)http.del(api+'/decks/'+id,null,owner);}
}
