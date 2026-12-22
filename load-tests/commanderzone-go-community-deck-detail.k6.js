import http from 'k6/http';
import {check} from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go='http://web-api:8092';
function canon(x){if(Array.isArray(x))return x.map(canon);if(x&&typeof x==='object')return Object.fromEntries(Object.keys(x).sort().map(k=>[k,canon(x[k])]));return x;}
function normalized(x){let data=x.json();if(data.snapshot)delete data.snapshot;return canon(data);}
function compare(path,p={},analysis=false){
 const a=http.get(api+path,p),b=http.get(go+path,p);
 const aa=analysis?normalized(a):canon(a.json()),bb=analysis?normalized(b):canon(b.json());
 const same=a.status===b.status&&JSON.stringify(aa)===JSON.stringify(bb);
 if(!same){const diff=(a,b,path)=>{if(JSON.stringify(a)===JSON.stringify(b))return null;if(a&&b&&typeof a==='object'&&typeof b==='object'){for(const k of new Set([...Object.keys(a),...Object.keys(b)])){const d=diff(a[k],b[k],path+'.'+k);if(d)return d;}}return {path,a,b};};console.log(JSON.stringify({path,diff:diff(aa,bb,'')}).slice(0,2000));}
 check(b,{[path+' parity']:()=>same,[path+' Go']:r=>r.headers['X-Cz-Backend']==='go'});
 return b;
}
export default function(){
 const login=http.post(api+'/auth/login',JSON.stringify({email:'test01@test.com',password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});
 if(login.status!==200)throw Error('login failed');
 const auth={headers:{Authorization:'Bearer '+login.json('token'),'Content-Type':'application/json'}};
 const ids=[];
 try {
  for(const [visibility,valid] of [['public',true],['private',true],['public',false]]){
   const created=http.post(api+'/decks',JSON.stringify({name:'P64-'+Date.now(),visibility}),auth);
   const id=created.json('deck.id');
   if(!id)throw Error(created.body);ids.push(id);
   if(!valid)continue;
   for(const [scryfallId,quantity,section] of [['0f16252d-0692-43f6-b980-ed9a6d937637',1,'commander'],['0563dcbc-59da-468a-97ed-37cd5e36d14a',99,'main']]){
    const added=http.post(api+'/decks/'+id+'/cards',JSON.stringify({scryfallId,quantity,section}),auth);
    if(added.status!==201)throw Error(added.body);
   }
   if(!http.post(api+'/decks/'+id+'/validate-commander',null,auth).json('valid'))throw Error('invalid fixture');
  }
  const path='/community/decks/'+ids[0];
  const detail=compare(path);
  const slug=detail.json('deck.publicSlug');
  if(!slug)throw Error('missing slug');
  compare('/community/decks/'+slug+'?lang=es');
  compare(path+'?lang=en',auth);
  const login2=http.post(api+'/auth/login',JSON.stringify({email:'test02@test.com',password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});
  if(login2.status!==200)throw Error('second login failed');
  const viewer={headers:{Authorization:'Bearer '+login2.json('token'),'Content-Type':'application/json'}};
  const like=http.post(api+path+'/like','{}',viewer);
  check(like,{'fixture liked':r=>r.status===200&&r.json('deck.likedByViewer')===true});
  const liked=compare(path,viewer);
  check(liked,{'viewer like visible':r=>r.json('deck.likedByViewer')===true});
  check(compare(path),{'anonymous like hidden':r=>r.json('deck.likedByViewer')===false});
  compare(path+'?lang=invalid');
  for(const id of ids.slice(1)){
   for(const suffix of ['','/analysis','/analysis/advanced']){
    const b=compare('/community/decks/'+id+suffix,auth);
    check(b,{'private or invalid denied':r=>r.status===404});
   }
  }
  compare('/community/decks/missing');
  // Run Go first on cold snapshots, then compare the shared snapshot against PHP.
  for(const suffix of ['/analysis?view=bracket','/analysis','/analysis/advanced?lang=es']){
   const cold=http.get(go+path+suffix);
   check(cold,{[suffix+' cold Go']:r=>r.status===200&&r.headers['X-Cz-Backend']==='go'&&r.json('snapshot.hit')===false});
   compare(path+suffix,{},true);
  }
  const sample=http.get(api+'/community/decks').json('decks').filter(d=>d.id!==ids[0])[0];
  if(sample)compare('/community/decks/'+sample.id+'?lang=es');
 }catch(e){check(null,{execution:()=>false});throw e;}finally{for(const id of ids)http.del(api+'/decks/'+id,null,auth);}
}
