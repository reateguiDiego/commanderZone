import http from 'k6/http';
import {check} from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go='http://web-api:8092';
function canonical(x){if(Array.isArray(x))return x.map(canonical);if(x&&typeof x==='object')return Object.fromEntries(Object.keys(x).sort().map(k=>[k,canonical(x[k])]));return x;}
function previewShape(items){return items.length===3&&new Set(items.map(x=>x.id)).size===3&&items.every((x,i)=>x.id&&x.name&&x.scryfallId&&x.slug&&x.timesPlayed>=500&&x.timesPlayed<=3000&&Array.isArray(x.cardFaces)&&(!i||items[i-1].timesPlayed>=x.timesPlayed));}
export default function(){
 for(let i=0;i<3;i++){
  const r=http.get(go+'/landing/preview');
  check(r,{'landing Go':r=>r.status===200&&r.headers['X-Cz-Backend']==='go','landing contract':r=>Object.keys(r.json()).sort().join(',')==='cardName,displayName'&&typeof r.json('cardName')==='string'&&r.json('cardName').length>0&&typeof r.json('displayName')==='string'&&r.json('displayName').length>0});
 }
 for(const q of ['', '?lang=es','?lang=invalid']){
  const a=http.get(api+'/community'+q),b=http.get(go+'/community'+q);
  check(b,{[q+' Go']:r=>r.headers['X-Cz-Backend']==='go',[q+' status']:r=>r.status===a.status});
  if(b.status!==200){check(b,{'error contract':r=>JSON.stringify(canonical(r.json()))===JSON.stringify(canonical(a.json()))});continue;}
  check(b,{[q+' top decks parity']:r=>JSON.stringify(canonical(r.json('decks')))===JSON.stringify(canonical(a.json('decks'))),[q+' public count']:r=>r.json('publicDeckCount')===a.json('publicDeckCount'),[q+' commander preview']:r=>previewShape(r.json('commanders')),[q+' card preview']:r=>previewShape(r.json('cards'))});
 }
 const login=http.post(api+'/auth/login',JSON.stringify({email:'test01@test.com',password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});
 if(login.status!==200){check(null,{login:()=>false});throw Error('login failed')}
 const p={headers:{Authorization:'Bearer '+login.json('token'),'Content-Type':'application/json'}};
 for(const path of ['/landing/preview','/community']){
  check(http.get(go+path,p),{[path+' authenticated Go']:r=>r.status===200&&r.headers['X-Cz-Backend']==='go'});
 }
}
