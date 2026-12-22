import http from 'k6/http';import ws from 'k6/ws';import {check} from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};const api='http://api',go='http://web-api:8092';function auth(n){const r=http.post(api+'/auth/login',JSON.stringify({email:`test0${n}@test.com`,password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});if(r.status!==200)throw Error('login failed');return {headers:{Authorization:`Bearer ${r.json('token')}`,'Content-Type':'application/json'}};}
export default function(){const users=[auth(1),auth(2)],outsider=auth(3),decks=[];let room,game;const post=(host,path,p,body={})=>http.post(host+path,JSON.stringify(body),p);function assert(r,status,label){check(r,{[label+' status']:r=>r.status===status,[label+' Go']:r=>r.headers['X-Cz-Backend']==='go'});if(r.status!==status)throw Error(label+' '+r.body.slice(0,1000));}
 try{for(const p of users){const d=post(go,'/decks',p,{name:'Start fixture'}).json('deck.id');decks.push(d);for(const [scryfallId,quantity,section] of [['0f16252d-0692-43f6-b980-ed9a6d937637',1,'commander'],['0563dcbc-59da-468a-97ed-37cd5e36d14a',99,'main']]){const r=post(go,`/decks/${d}/cards`,p,{scryfallId,quantity,section});if(r.status!==201)throw Error(r.body);}}
 room=post(go,'/rooms',users[0],{maxPlayers:2,deckId:decks[0]}).json('room.id');const start=`/rooms/${room}/start`;assert(post(go,start,outsider),403,'foreign start');assert(post(go,start,users[0]),400,'not full');assert(post(go,`/rooms/${room}/join`,users[1],{deckId:decks[1]}),200,'join');assert(post(go,start,users[0]),400,'missing rolls');let ordered;
 for(let i=0;i<20;i++){for(const p of users){const r=post(go,`/rooms/${room}/roll-turn`,p);if(r.status!==200&&r.status!==409)throw Error(r.body);}const p=http.get(go+'/rooms/'+room,users[0]).json('room.players');if(p.every(x=>x.turnRolls.length)&&p[0].turnRolls.join('-')!==p[1].turnRolls.join('-')){ordered=p;break;}}if(!ordered)throw Error('unresolved rolls');const started=post(go,start,users[0]);assert(started,201,'start');game=started.json('game.id');const snap=started.json('game.snapshot');const own=ordered.find(p=>p.user.displayName==='test01').user.id,opponent=ordered.find(p=>p.user.displayName==='test02').user.id;console.log(JSON.stringify({ownHand:snap.players[own].zones.hand.slice(0,1),handSize:snap.players[own].zones.hand.length}));check(started,{'turn order':()=>snap.turn.activePlayerId===ordered[0].user.id,'mulligan phase':()=>snap.gamePhase==='MULLIGAN','own hand':()=>snap.players[own].zones.hand.length===7&&snap.players[own].zones.hand.every(c=>c.scryfallId),'opponent hidden':()=>snap.players[opponent].zones.hand.every(c=>c.hidden&&!c.scryfallId),'room started':r=>r.json('room.status')==='started'});assert(post(go,start,users[0]),409,'duplicate start');
 for(let i=0;i<2;i++){const t=post(api,`/games/${game}/websocket-ticket`,users[i]);if(t.status!==200)throw Error(t.body);const url=t.json('websocketUrl').replace(/ws:\/\/[^/]+/,'ws://game-runtime:8091');let ack=false;const action='start-fixture-keep-'+i;const r=ws.connect(url,{},socket=>{socket.on('open',()=>socket.send(JSON.stringify({kind:'mulligan.keep',gameId:game,messageId:action,clientActionId:action})));socket.on('message',raw=>{const m=JSON.parse(raw);if(m.kind==='patch.v2'&&m.ackClientActionId===action){ack=true;socket.close()}else if(m.kind==='error'||m.kind==='resync_required'){console.log(JSON.stringify(m));socket.close()}});socket.setTimeout(()=>socket.close(),10000)});check(r,{['runtime keep '+i]:r=>r.status===101&&ack});}
 const final=http.get(api+`/games/${game}/snapshot`,users[0]);check(final,{'runtime transitioned to playing':r=>r.status===200&&r.json('game.snapshot.gamePhase')==='PLAYING'});
 const votePath='/games/'+game+'/rematch-vote';
 const first=post(go,votePath,users[0],{vote:'play_again',clientActionId:'rematch-one'});
 assert(first,200,'first vote');check(first,{'wait for gameplay':r=>r.json('status')==='waiting_for_game_end'});
 const replay=post(go,votePath,users[0],{vote:'play_again',clientActionId:'rematch-one'});
 assert(replay,200,'replay');check(replay,{'deduplicated':r=>r.json('deduplicated')===true,'revision never regresses':r=>r.json('controlPlane.controlPlaneRevision')>=first.json('controlPlane.controlPlaneRevision'),'vote unchanged':r=>Object.keys(first.json('controlPlane.rematch.votes')).every(id=>['vote','clientActionId','votedAt'].every(key=>r.json('controlPlane.rematch.votes')[id]?.[key]===first.json('controlPlane.rematch.votes')[id]?.[key]))});
 assert(post(go,votePath,users[0],{vote:'play_again',clientActionId:'stale'}),409,'stale vote');
 assert(post(go,votePath,outsider,{vote:'play_again',clientActionId:'foreign'}),403,'foreign vote');
 const t=post(api,'/games/'+game+'/websocket-ticket',users[1]);
 const url=t.json('websocketUrl').replace(/ws:\/\/[^/]+/,'ws://game-runtime:8091');
 let ack=false;
 const action='rematch-fixture-concede';
 const version=final.json('game.snapshot.version');
 const socketResult=ws.connect(url,{},socket=>{
 socket.on('open',()=>socket.send(JSON.stringify({kind:'command.v2',gameId:game,messageId:action,clientActionId:action,baseVersion:version,type:'game.concede',payload:{playerId:opponent}})));
 socket.on('message',raw=>{const m=JSON.parse(raw);if(m.kind==='patch.v2'&&m.ackClientActionId===action){ack=true;socket.close()}else if(m.kind==='error'||m.kind==='resync_required'){console.log(raw);socket.close()}});
 socket.setTimeout(()=>socket.close(),10000);
 });
 check(socketResult,{'concession acknowledged':r=>r.status===101&&ack});
 const ready=post(go,votePath,users[1],{vote:'play_again',clientActionId:'rematch-two'});
 assert(ready,200,'second vote');
 check(ready,{'same room ready':r=>r.json('status')==='room_ready'&&r.json('room.id')===room,'rolls reset':r=>r.json('room.players').every(p=>p.turnRolls.length===0),'decks retained':r=>r.json('room.players').length===2});
 assert(http.del(go+'/rooms/'+room,null,users[0]),204,'cleanup rematch room');room=null; }catch(e){check(null,{'execution':()=>false});throw e;}finally{if(room){if(game){for(const p of users)post(api,`/rooms/${room}/leave`,p);}else http.del(api+'/rooms/'+room,null,users[0]);}for(let i=0;i<decks.length;i++)http.del(api+'/decks/'+decks[i],null,users[i]);}}




