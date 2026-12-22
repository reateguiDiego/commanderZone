import http from 'k6/http';
import {check} from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go='http://web-api:8092';
function canonical(x){if(Array.isArray(x))return x.map(canonical);if(x&&typeof x==='object')return Object.fromEntries(Object.keys(x).sort().map(k=>[k,canonical(x[k])]));return x;}
function eq(a,b){return JSON.stringify(canonical(a))===JSON.stringify(canonical(b));}
function auth(email){const r=http.post(api+'/auth/login',JSON.stringify({email,password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});return {headers:{Authorization:`Bearer ${r.json('token')}`,'Content-Type':'application/json'}};}
export default function(){
 const p=auth('test01@test.com'),other=auth('test02@test.com');let folder,deck,room;
 function request(method,path,body,status,params=p){const r=http.request(method,go+path,body===null?null:JSON.stringify(body),params);check(r,{[method+' '+path+' '+status+' '+JSON.stringify(body)]:r=>r.status===status,[method+' '+path+' Go '+JSON.stringify(body)]:r=>r.headers['X-Cz-Backend']==='go'});if(r.status!==status){console.log(r.body);throw Error('unexpected status '+r.status);}return r;}
 function parity(path,actual){const php=http.get(api+path,p);check(php,{[path+' PHP parity']:r=>r.status===200&&eq(r.json(),actual)});}
 try{
  const f=request('POST','/deck-folders',{name:'Go CRUD folder',visibility:'public'},201).json('folder');folder=f.id;
  const d=request('POST','/decks',{name:'Go CRUD deck',folderId:folder,visibility:'public'},201).json('deck');deck=d.id;parity('/decks/'+deck,{deck:d});
  check(d,{'public slug':d=>d.publicSlug===`deck-go-crud-deck-commander-${deck.slice(-8)}`,'private slug pattern':d=>/^deck-go-crud-deck-commander-[a-f0-9]{8}$/.test(d.slug)});
  const updated=request('PATCH','/decks/'+deck,{name:'Edited deck',backgroundName:'free_2',sleevesName:'yore_2'},200).json('deck');parity('/decks/'+deck,{deck:updated});check(updated,{'stable editor slug':x=>x.slug===d.slug,'updated public slug':x=>x.publicSlug===`deck-edited-deck-commander-${deck.slice(-8)}`});
  request('PATCH','/decks/'+deck,{name:'Denied'},404,other);request('DELETE','/decks/'+deck,null,404,other);request('PATCH','/deck-folders/'+folder,{name:'Denied'},404,other);
  request('PATCH','/decks/'+deck,{name:' '},400);request('PATCH','/decks/'+deck,{format:'modern'},400);request('PATCH','/decks/'+deck,{backgroundName:'invalid'},400);request('PATCH','/decks/'+deck,{folderId:'missing'},404);
  const filled=http.post(api+'/decks/'+deck+'/cards',JSON.stringify({scryfallId:'000ce65b-5347-4a88-81af-be9053e4d3f3',quantity:1,section:'main'}),p);check(filled,{'card fixture created':r=>r.status===201});
  const edited=request('PATCH','/decks/'+deck,{visibility:'private'},200).json('deck');parity('/decks/'+deck,{deck:edited});check(edited,{'cards retained':x=>x.cards.length===1,'public slug retained':x=>x.publicSlug===updated.publicSlug});
  request('PATCH','/deck-folders/'+folder,{name:'Renamed',visibility:'private'},200);request('DELETE','/deck-folders/'+folder,null,204);folder=null;
  const moved=http.get(api+'/decks/'+deck,p).json('deck');check(moved,{'folder removed without deleting deck':x=>x.folderId===null});
  const createdRoom=http.post(api+'/rooms',JSON.stringify({visibility:'private',maxPlayers:2,deckId:deck}),p);check(createdRoom,{'room fixture created':r=>r.status===201});if(createdRoom.status===201){room=createdRoom.json('room.id');request('DELETE','/decks/'+deck,null,409);http.del(api+'/rooms/'+room,null,p);room=null;}
  request('DELETE','/decks/'+deck,null,204);request('GET','/decks/'+deck,null,404);deck=null;
 }finally{if(room)http.del(api+'/rooms/'+room,null,p);if(deck)http.del(api+'/decks/'+deck,null,p);if(folder)http.del(api+'/deck-folders/'+folder,null,p);}
}

