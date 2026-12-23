import http from 'k6/http';
import {check} from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go='http://web-api:8092';
function canonical(x){if(Array.isArray(x))return x.map(canonical);if(x&&typeof x==='object')return Object.fromEntries(Object.keys(x).sort().map(k=>[k,canonical(x[k])]));return x;}
function compare(path,params={}){
 const a=http.get(api+path,params),b=http.get(go+path,params);
 const same=a.status===b.status&&JSON.stringify(canonical(a.json()))===JSON.stringify(canonical(b.json()));
 if(!same)console.log(JSON.stringify({path,a:a.json(),b:b.json()}).slice(0,2000));
 check(b,{[path+' parity']:()=>same,[path+' Go']:r=>r.headers['X-Cz-Backend']==='go'});
 return b;
}
export default function(){
 for(const query of ['', '?page=999', '?page=-1','?q=April','?commander=Deadpool','?format=commander','?format=invalid','?colors=U','?colors=CU','?lang=es','?lang=invalid','?bracket=9']){
  const result=compare('/community/users/diego'+query);
  if(result.status===200)check(result,{'public fields only':r=>JSON.stringify(Object.keys(r.json('user')).sort())===JSON.stringify(['avatar','canonicalPath','displayName','displayNameStyle','id','username'])});
 }
 compare('/community/users/DIEGO');
 compare('/community/users/test01');
 compare('/community/users/missing-phase63-profile');
 const login=http.post(api+'/auth/login',JSON.stringify({email:'test01@test.com',password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});
 if(login.status!==200)throw Error('login failed');
 const auth={headers:{Authorization:'Bearer '+login.json('token'),'Content-Type':'application/json'}};
 compare('/community/users/diego',auth);
 const ids=[];
 const name='P63-'+Date.now();
 try{
  for(const [visibility,valid] of [['public',true],['private',true],['public',false]]){
   const created=http.post(api+'/decks',JSON.stringify({name,visibility}),auth);
   const id=created.json('deck.id');
   if(!id)throw Error(created.body);ids.push(id);
   if(!valid)continue;
   for(const [scryfallId,quantity,section] of [['0f16252d-0692-43f6-b980-ed9a6d937637',1,'commander'],['0563dcbc-59da-468a-97ed-37cd5e36d14a',99,'main']]){
    const added=http.post(api+'/decks/'+id+'/cards',JSON.stringify({scryfallId,quantity,section}),auth);
    if(added.status!==201)throw Error(added.body);
   }
   if(!http.post(api+'/decks/'+id+'/validate-commander',null,auth).json('valid'))throw Error('invalid fixture');
  }
  const b=compare('/community/users/test01?q='+encodeURIComponent(name));
  check(b,{'only valid public owned deck':r=>r.json('total')===1&&r.json('decks')[0].id===ids[0],'page statistics':r=>r.json('page')===1&&r.json('limit')===20&&r.json('totalPages')===1&&r.json('hasMore')===false});
  const owner=compare('/community/users/test01?q='+encodeURIComponent(name),auth);
  check(owner,{'owner privacy':r=>r.json('decks').length===1&&r.json('decks')[0].id===ids[0]});
 }catch(e){check(null,{execution:()=>false});throw e;}finally{for(const id of ids)http.del(api+'/decks/'+id,null,auth);}
}
