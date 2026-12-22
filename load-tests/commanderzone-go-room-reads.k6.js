import http from 'k6/http';import {check} from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};const api='http://api',go='http://web-api:8092';
function auth(n){const r=http.post(api+'/auth/login',JSON.stringify({email:`test0${n}@test.com`,password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});if(r.status!==200)throw Error('login failed');return {headers:{Authorization:`Bearer ${r.json('token')}`,'Content-Type':'application/json'}};}
function canon(x){if(Array.isArray(x))return x.map(canon);if(x&&typeof x==='object')return Object.fromEntries(Object.keys(x).sort().map(k=>[k,canon(x[k])]));return x;}
function compare(path,p,label){const a=http.get(api+path,p),b=http.get(go+path,p);const same=a.status===b.status&&JSON.stringify(canon(a.json()))===JSON.stringify(canon(b.json()));if(!same)console.log(JSON.stringify({label,php:a.json(),go:b.json()}).slice(0,3000));check(b,{[label+' parity']:()=>same,[label+' Go']:r=>r.headers['X-Cz-Backend']==='go'});}
export default function(){const p=auth(1),other=auth(2);let id,deck;try{
 const fixture=http.post(api+'/decks',JSON.stringify({name:'Room read fixture'}),p);deck=fixture.json('deck.id');if(!deck)throw Error(fixture.body);
 const added=http.post(api+`/decks/${deck}/cards`,JSON.stringify({scryfallId:'0f16252d-0692-43f6-b980-ed9a6d937637',quantity:1,section:'commander'}),p);if(added.status!==201)throw Error(added.body);
 const created=http.post(api+'/rooms',JSON.stringify({visibility:'private',deckId:deck}),p);id=created.json('room.id');if(!id)throw Error(created.body);
 compare('/rooms/'+id,p,'owner detail');compare('/rooms/'+id,other,'direct private link');compare('/rooms/current',p,'current with deck');compare('/rooms/current',other,'other current');compare('/rooms/missing',p,'missing room');
 const presence=http.post(go+'/rooms/'+id+'/presence','{}',p);
 check(presence,{'member presence':r=>r.status===204&&r.headers['X-Cz-Backend']==='go'});
 const foreignPresence=http.post(go+'/rooms/'+id+'/presence','{}',other);
 check(foreignPresence,{'outsider presence rejected':r=>r.status===404&&r.headers['X-Cz-Backend']==='go'});
 http.del(api+'/rooms/'+id,null,p);id=null;compare('/rooms/current',p,'no current room');
 }catch(e){check(null,{'execution':()=>false});throw e;}finally{if(id)http.del(api+'/rooms/'+id,null,p);if(deck)http.del(api+'/decks/'+deck,null,p);}}
