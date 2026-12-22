import http from 'k6/http';
import {check} from 'k6';
import crypto from 'k6/crypto';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go='http://web-api:8092';
function canon(x){if(Array.isArray(x))return x.map(canon);if(x&&typeof x==='object')return Object.fromEntries(Object.keys(x).sort().map(k=>[k,canon(x[k])]));return x;}
function compare(path){const a=http.get(api+path),b=http.get(go+path);const same=a.status===b.status&&JSON.stringify(canon(a.json()))===JSON.stringify(canon(b.json()));if(!same)console.log(JSON.stringify({path,a:a.json(),b:b.json()}).slice(0,2500));check(b,{[path+' parity']:()=>same,[path+' Go']:r=>r.headers['X-Cz-Backend']==='go'});}
export default function(){
 for(const endpoint of ['top-commanders','top-cards']){
  for(const query of ['', '?colors=U&type=creature','?colors=C&type=artifact','?colors=W,U&lang=es','?type=invalid','?colors=CU','?lang=invalid']){
   const path='/community/'+endpoint+query,a=http.get(api+path),b=http.get(go+path);
   if(query.includes('invalid')||query.includes('CU')){check(b,{[path+' invalid parity']:r=>r.status===a.status&&JSON.stringify(canon(r.json()))===JSON.stringify(canon(a.json()))});continue;}
   const data=b.json(),items=data.items||[];
   check(b,{[path+' Go']:r=>r.status===200&&r.headers['X-Cz-Backend']==='go',[path+' count']:()=>data.total===a.json('total')&&items.length===Math.min(data.total,100),[path+' preview']:()=>data.isPreview===true&&data.message===a.json('message'),[path+' item shape']:()=>items.every(x=>x.id&&x.scryfallId&&x.slug&&x.canonicalPath&&x.timesPlayed>=500&&x.timesPlayed<=3000&&Array.isArray(x.colors)&&Array.isArray(x.cardFaces)),[path+' order']:()=>items.every((x,i)=>i===0||items[i-1].timesPlayed>=x.timesPlayed),[path+' unique']:()=>new Set(items.map(x=>x.id)).size===items.length});
  }
 }
 const list=http.get(api+'/community/decks').json('decks');
 const first=list.find(x=>x.commanderName);
 if(!first)throw Error('Missing public deck fixture');
 const deck=http.get(api+'/community/decks/'+first.id).json('deck');
 const commanders=deck.commanders||[];
 if(!commanders.length)throw Error('Missing commander fixture');
 for(const card of commanders.slice(0,2)){
  const id=card.scryfallId||card.card?.scryfallId;
  if(!id)continue;
  const suffix=id.replace(/-/g,'').slice(-8);
  compare('/community/commanders/fixture-'+suffix);
  compare('/community/cards/fixture-'+suffix+'?lang=es');
 }
 compare('/community/cards/missing-00000000');
 compare('/community/commanders/missing-00000000');
 compare('/community/cards/missing-00000000?lang=invalid');
}
