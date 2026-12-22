import http from 'k6/http';import {check} from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go=__ENV.GO_URL||'http://web-api:8092';
export default function(){
 const login=http.post(api+'/auth/login',JSON.stringify({email:'test01@test.com',password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});const p={headers:{Authorization:`Bearer ${login.json('token')}`,'Content-Type':'application/json'}};
 const name='Cache fixture '+Math.floor(Math.random()*10000);const created=http.post(api+'/decks',JSON.stringify({name,visibility:'public'}),p);const id=created.json('deck.id');if(!id){check(created,{'fixture created':()=>false});throw Error(created.body);}
 try{for(const [scryfallId,quantity,section] of [['0f16252d-0692-43f6-b980-ed9a6d937637',1,'commander'],['0563dcbc-59da-468a-97ed-37cd5e36d14a',99,'main']]){const r=http.post(api+`/decks/${id}/cards`,JSON.stringify({scryfallId,quantity,section}),p);if(r.status!==201)throw Error(r.body);}
 const validate=http.post(api+`/decks/${id}/validate-commander`,null,p);if(!validate.json('valid'))throw Error(validate.body);
 const path=`/community/decks?q=${encodeURIComponent(name)}`;const get=()=>http.get(api+path,p).json('decks').find(x=>x.id===id);
 const ownerPath=`/community/users/test01?q=${encodeURIComponent(name)}`;const getOwner=()=>http.get(api+ownerPath,p).json('decks').find(x=>x.id===id);const beforeOwner=getOwner();const before=get();const result=http.get(go+`/decks/${id}/analysis?view=bracket`,p);const after=get();const afterOwner=getOwner();
 console.log(JSON.stringify({before:before?.bracket,after:after?.bracket,analysis:result.json('bracket.bracket'),backend:result.headers['X-Cz-Backend']}));
 check(result,{'cold Go':r=>r.status===200&&r.headers['X-Cz-Backend']==='go'&&r.json('snapshot.hit')===false,'community updates immediately':()=>before&&before.bracket===null&&after?.bracket?.bracket===result.json('bracket.bracket'),'owner updates immediately':()=>beforeOwner?.bracket===null&&afterOwner?.bracket?.bracket===result.json('bracket.bracket')});
 }catch(e){check(null,{'fixture execution':()=>false});throw e;}finally{http.del(api+`/decks/${id}`,null,p);}}

