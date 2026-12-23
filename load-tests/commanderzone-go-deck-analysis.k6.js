import http from 'k6/http';
import { check } from 'k6';
export const options = {vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api', go='http://web-api:8092';
export default function(){
 const login=http.post(api+'/auth/login',JSON.stringify({email:'test01@test.com',password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});
 if(login.status!==200)throw Error('login failed '+login.status);
 const p={headers:{Authorization:`Bearer ${login.json('token')}`,'Content-Type':'application/json'}};
 const created=http.post(api+'/decks',JSON.stringify({name:'Analysis fixture'}),p);
 if(created.status!==201){check(created,{'fixture created':()=>false});throw Error('fixture creation failed '+created.status+' '+created.body);}
 const id=created.json('deck.id');
 try {
  const add=http.post(api+`/decks/${id}/cards`,JSON.stringify({scryfallId:'0563dcbc-59da-468a-97ed-37cd5e36d14a',quantity:35,section:'main'}),p);
  if(add.status!==201){check(add,{'fixture card created':()=>false});throw Error('card creation failed '+add.status+' '+add.body);}
  for(const suffix of ['?view=bracket','','/advanced']){
   const path=`/decks/${id}/analysis${suffix}`;
   const cold=http.get(go+path,p), warm=http.get(go+path,p),php=http.get(api+path,p);
   console.log(JSON.stringify({suffix,status:[cold.status,warm.status,php.status],backend:cold.headers['X-Cz-Backend'],cold:cold.json('snapshot'),warm:warm.json('snapshot'),php:php.json('snapshot'),ms:cold.timings.duration}));
   check(cold,{[suffix+' cold Go']:r=>r.status===200&&r.headers['X-Cz-Backend']==='go'&&r.json('snapshot.hit')===false});
   check(warm,{[suffix+' warm Go']:r=>r.status===200&&r.headers['X-Cz-Backend']==='go'&&r.json('snapshot.hit')===true});
   check(php,{[suffix+' PHP snapshot']:r=>r.status===200&&r.json('snapshot.hit')===true});
   if(suffix==='/advanced') {
    check(cold,{'advanced issue detector':r=>{const issues=r.json('issues');return Array.isArray(issues)&&issues.some(i=>i.code==='low_permanent_ramp')&&issues.some(i=>i.code==='low_draw')&&issues.every(i=>i.title&&i.message&&i.evidence&&i.suggestedActionType);}});
   }
  }
  const changed=http.post(api+`/decks/${id}/cards`,JSON.stringify({scryfallId:'000ce65b-5347-4a88-81af-be9053e4d3f3',quantity:1,section:'main'}),p);
  check(changed,{'fixture mutation':r=>r.status===201});
  for(const suffix of ['?view=bracket','','/advanced']){
   const path=`/decks/${id}/analysis${suffix}`,r=http.get(go+path,p),php=http.get(api+path,p);
   check(r,{[suffix+' invalidation Go']:r=>r.status===200&&r.headers['X-Cz-Backend']==='go'&&r.json('snapshot.hit')===false&&r.json('snapshot.reason')==='deck_hash_changed',[suffix+' PHP updated snapshot']:()=>php.json('snapshot.hit')===true});
  }
 }finally{http.del(api+`/decks/${id}`,null,p);}
}



