import http from 'k6/http';import {check} from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go='http://web-api:8092';
function canon(x){if(Array.isArray(x))return x.map(canon);if(x&&typeof x==='object')return Object.fromEntries(Object.keys(x).sort().map(k=>[k,canon(x[k])]));return x;}
function eq(a,b){return JSON.stringify(canon(a))===JSON.stringify(canon(b));}
function compare(a,b,label){const pass=a.status===b.status&&eq(a.json(),b.json());if(!pass)console.log(JSON.stringify({label,a:a.json(),b:b.json()}).slice(0,2500));check(b,{[label+' parity']:()=>pass,[label+' Go']:r=>r.headers['X-Cz-Backend']==='go'});}
export default function(){const login=http.post(api+'/auth/login',JSON.stringify({email:'test01@test.com',password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});const p={headers:{Authorization:`Bearer ${login.json('token')}`,'Content-Type':'application/json'}};const ids=[];
 const post=(host,path,body)=>http.post(host+path,JSON.stringify(body),p);
 const fixture='Commander\n1 Fresh Meat\nDeck\n2 Island\nSideboard\n1 Nonexistent Test Card XYZ';
 try{
 for(const body of [{decklist:fixture},{format:'moxfield',decklist:'About\nName Test\n1x Fresh Meat (C21) 195 [Commander]\n2x Island (M21) 265 *F*'},{decklist:'Commanders (1)\n1 Fresh Meat\nMainboard (2)\n2 Island'},{decklist:''},{format:'invalid',decklist:'1 Island'}])compare(post(api,'/decklists/parse',body),post(go,'/decklists/parse',body),'preview '+JSON.stringify(body));
 const quick={name:'Quick parity',cards:[{scryfallId:'000ce65b-5347-4a88-81af-be9053e4d3f3',section:'commander'},{scryfallId:'0018e4ea-8c46-4bb0-ade1-6b2a4f67c471',quantity:2},{name:'Nonexistent Test Card XYZ'}],visibility:'public'};
 const a=post(api,'/decks/quick-build',quick),b=post(go,'/decks/quick-build',quick);for(const r of [a,b])if(r.status===201)ids.push(r.json('deck.id'));check(b,{'quick succeeds':r=>r.status===201&&a.status===201,'quick Go':r=>r.headers['X-Cz-Backend']==='go','quick missing parity':r=>eq(r.json('missingCards'),a.json('missingCards')),'quick cards':r=>r.json('deck.cards').length===2});if(b.status!==201)throw Error(b.body);const id=b.json('deck.id');
 for(const format of ['plain','moxfield','archidekt','invalid'])compare(http.get(api+`/decks/${id}/export?format=${format}`,p),http.get(go+`/decks/${id}/export?format=${format}`,p),'export '+format);
 const imp=post(go,`/decks/${id}/import`,{decklist:fixture,format:'plain'});check(imp,{'import status':r=>r.status===200,'import Go':r=>r.headers['X-Cz-Backend']==='go','import resolved':r=>r.json('summary.importedCards')===3,'import missing':r=>r.json('summary.missingCards')===1,'import invalid deck':r=>r.json('deck.valid')===false});if(imp.status!==200)throw Error(imp.body);check(imp,{'persisted deck parity':r=>eq(r.json('deck'),http.get(api+`/decks/${id}`,p).json('deck'))});
 const conflict=post(go,`/decks/${id}/import`,{decklist:fixture,commanderScryfallId:'0018e4ea-8c46-4bb0-ade1-6b2a4f67c471'});check(conflict,{'conflict rejected':r=>r.status===400,'rollback':()=>eq(imp.json('deck'),http.get(api+`/decks/${id}`,p).json('deck'))});
 }finally{for(const id of ids)http.del(api+'/decks/'+id,null,p);}}
