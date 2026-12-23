import http from 'k6/http';import {check} from 'k6';import encoding from 'k6/encoding';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};const api='http://api',go=__ENV.GO_URL||'http://web-api:8092';
function login(n){const r=http.post(api+'/auth/login',JSON.stringify({email:`test0${n}@test.com`,password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});const token=r.json('token');return {id:JSON.parse(encoding.b64decode(token.split('.')[1],'rawurl','s')).id,p:{headers:{Authorization:`Bearer ${token}`,'Content-Type':'application/json'}}};}
function post(host,path,user,body){return http.post(host+path,body?JSON.stringify(body):null,user.p);}
export default function(){const owner=login(1),friend=login(2),other=login(3);let room,deck;try{
 const created=post(api,'/rooms',owner,{visibility:'private',maxPlayers:2});room=created.json('room.id');if(!room)throw Error(created.body);
 const fixture=post(go,'/decks',friend,{name:'Invite validation'});deck=fixture.json('deck.id');const invite=()=>post(go,`/rooms/${room}/invites`,owner,{userId:friend.id}).json('invite.id');let id=invite();const path=()=>`/rooms/invites/${id}`;
 function assert(r,status,label){check(r,{[label+' status']:r=>r.status===status,[label+' Go']:r=>r.headers['X-Cz-Backend']==='go'});if(r.status!==status)throw Error(label+' '+r.body);}
 assert(post(go,path()+'/accept',other),404,'foreign invite');assert(post(go,path()+'/accept',friend,{deckId:'missing'}),400,'missing deck');const invalid=post(go,path()+'/accept',friend,{deckId:deck});assert(invalid,400,'invalid deck');check(invalid,{'validation attached':r=>r.json('validation.valid')===false&&r.json('validation.errors').length===2,'pending preserved':()=>http.get(api+`/rooms/${room}/invites`,owner.p).json('data').some(x=>x.id===id)});
 assert(post(go,path()+'/decline',friend),200,'decline');assert(post(go,path()+'/accept',friend),404,'declined cannot accept');id=invite();const accepted=post(go,path()+'/accept',friend);assert(accepted,200,'accept without deck');check(accepted,{'player joined':r=>r.json('room.players').some(x=>x.user.id===friend.id),'invite accepted':r=>r.json('invite.status')==='accepted','waiting log':r=>r.json('room.waitingLog').some(x=>x.label.includes('joined the room'))});assert(post(go,path()+'/accept',friend),404,'already accepted');
 http.del(api+'/rooms/'+room,null,owner.p);room=null;
 for(const [scryfallId,quantity,section] of [['0f16252d-0692-43f6-b980-ed9a6d937637',1,'commander'],['0563dcbc-59da-468a-97ed-37cd5e36d14a',99,'main']]){assert(post(go,`/decks/${deck}/cards`,friend,{scryfallId,quantity,section}),201,'valid fixture card');}
 room=post(api,'/rooms',owner,{visibility:'private',maxPlayers:2}).json('room.id');id=invite();
 const cold=post(go,path()+'/accept',friend,{deckId:deck});assert(cold,200,'accept with cold bracket');
 check(cold,{'selected deck persisted':r=>r.json('room.players').some(x=>x.user.id===friend.id&&x.deck.id===deck)});
 const snapshot=http.get(go+`/decks/${deck}/analysis?view=bracket`,friend.p);check(snapshot,{'invitation persisted bracket snapshot':r=>r.status===200&&r.json('snapshot.hit')===true});
 }finally{if(room)http.del(api+'/rooms/'+room,null,owner.p);if(deck)http.del(api+'/decks/'+deck,null,friend.p);}}



