import http from 'k6/http';
import {check} from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go='http://web-api:8092';
function canonical(x){if(Array.isArray(x))return x.map(canonical);if(x&&typeof x==='object')return Object.fromEntries(Object.keys(x).sort().map(k=>[k,canonical(x[k])]));return x;}
function eq(a,b){return JSON.stringify(canonical(a))===JSON.stringify(canonical(b));}
function diff(a,b,p=''){if(eq(a,b))return [];if(a&&b&&typeof a==='object'&&typeof b==='object')return [...new Set([...Object.keys(a),...Object.keys(b)])].flatMap(k=>diff(a[k],b[k],p+'/'+k));return [{p,a,b}];}
export default function(){
 const login=http.post(api+'/auth/login',JSON.stringify({email:'test01@test.com',password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});
 if(login.status!==200)throw Error('login failed '+login.status);
 const p={headers:{Authorization:`Bearer ${login.json('token')}`,'Content-Type':'application/json'}};
 const id='2936cd27-dea3-aaaa-ca47-f653aecf8c72',other='17877378-6836-4200-b4d9-cf3e7c09f94b';
 const slug=http.get(api+'/decks/'+id,p).json('deck.slug');
 for(const path of [`/decks/${id}`,`/decks/by-slug/${slug}`,`/decks/${id}/sections`,`/decks/${id}/tokens`,`/decks/${id}/tokens/editor`,`/decks/${other}`,`/decks/${other}/sections`,`/decks/${other}/tokens`,`/decks/${other}/tokens/editor`,`/decks/by-slug/nonexistent`]){
  const a=http.get(api+path,p),b=http.get(go+path,p);const x=a.json(),y=b.json();
  if(x.snapshot&&y.snapshot){delete x.snapshot.hit;delete x.snapshot.reason;delete y.snapshot.hit;delete y.snapshot.reason;}
  const exact=a.status===b.status&&eq(x,y);if(!exact)console.log(JSON.stringify({path,status:[a.status,b.status],diff:diff(x,y).slice(0,12)}));
  check(b,{[path+' parity']:()=>exact,[path+' Go']:r=>r.headers['X-Cz-Backend']==='go'});
 }
 const cached=http.get(go+`/decks/${id}/tokens/editor`,p);check(cached,{'snapshot hit':r=>r.json('snapshot.hit')===true,'snapshot fresh':r=>r.json('snapshot.reason')==='fresh'});
 const created=http.post(api+'/decks',JSON.stringify({name:'Token fixture',format:'commander'}),p);
 if(created.status!==201){check(created,{'fixture creation':()=>false});throw Error('fixture creation failed '+created.status+' '+created.body)};
 const fixture=created.json('deck.id');
 try {
  const path=`/decks/${fixture}/tokens/editor`;
  const initial=http.get(go+path,p);check(initial,{'new snapshot Go':r=>r.headers['X-Cz-Backend']==='go','new snapshot miss':r=>r.json('snapshot.hit')===false});
  const add=http.post(api+`/decks/${fixture}/cards`,JSON.stringify({scryfallId:'000ce65b-5347-4a88-81af-be9053e4d3f3',quantity:1,section:'main'}),p);
  if(add.status!==201){check(add,{'fixture card':()=>false});throw Error('fixture card failed '+add.status+' '+add.body)};
  const tokens=http.get(go+`/decks/${fixture}/tokens`,p),phpTokens=http.get(api+`/decks/${fixture}/tokens`,p);
  check(tokens,{'resolved token Go':r=>r.headers['X-Cz-Backend']==='go','resolved token present':r=>r.json('data').length===1&&phpTokens.json('data').length===1,'source parity':r=>eq(r.json('data.0.sourceCard'),phpTokens.json('data.0.sourceCard'))});
  const changed=http.get(go+path,p), php=http.get(api+path,p);
  check(changed,{'invalidated snapshot Go':r=>r.headers['X-Cz-Backend']==='go','snapshot invalidation':r=>r.json('snapshot.reason')==='deck_hash_changed','PHP recognizes Go snapshot':()=>php.json('snapshot.hit')===true,'snapshot token payload parity':()=>eq(changed.json('tokens'),php.json('tokens'))});
  const sections=http.get(go+`/decks/${fixture}/sections`,p);check(sections,{'sections token count':r=>r.json('counts.tokens')===1,'sections playable count':r=>r.json('counts.playableTotal')===1});
 }finally{http.del(api+`/decks/${fixture}`,null,p);}}


