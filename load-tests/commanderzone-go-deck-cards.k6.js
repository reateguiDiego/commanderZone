import http from 'k6/http';
import {check} from 'k6';
export const options={vus:1,iterations:1,thresholds:{checks:['rate==1']}};
const api='http://api',go='http://web-api:8092';
function canonical(x){if(Array.isArray(x))return x.map(canonical);if(x&&typeof x==='object')return Object.fromEntries(Object.keys(x).sort().map(k=>[k,canonical(x[k])]));return x;}
function eq(a,b){return JSON.stringify(canonical(a))===JSON.stringify(canonical(b));}
function auth(email){const r=http.post(api+'/auth/login',JSON.stringify({email,password:__ENV.USER_PASSWORD}),{headers:{'Content-Type':'application/json'}});return {headers:{Authorization:`Bearer ${r.json('token')}`,'Content-Type':'application/json'}};}
export default function(){
 const p=auth('test01@test.com'),other=auth('test02@test.com');let id;
 const card='000ce65b-5347-4a88-81af-be9053e4d3f3',second='0018e4ea-8c46-4bb0-ade1-6b2a4f67c471';
 function req(method,path,body,status,label,params=p){const r=http.request(method,go+path,body===null?null:JSON.stringify(body),params);check(r,{[label+' status']:r=>r.status===status,[label+' Go']:r=>r.headers['X-Cz-Backend']==='go'});if(r.status!==status){console.log(r.body);throw Error(label);}return r;}
 function parity(r,label){const php=http.get(api+'/decks/'+id,p);const a=r.json('deck'),b=php.json('deck');if(!eq(a,b))console.log(JSON.stringify({label,a,b}).slice(0,2000));check(php,{[label+' PHP parity']:()=>eq(a,b)});return a;}
 function line(d,section,sid=card){return d.cards.find(c=>c.section===section&&c.card.scryfallId===sid);}
 try{
  id=req('POST','/decks',{name:'Card parity',visibility:'public'},201,'create').json('deck.id');const base='/decks/'+id+'/cards';
  let d=parity(req('POST',base,{scryfallId:card,quantity:3},201,'add'),'add');let main=line(d,'main').id;
  d=parity(req('POST',base,{scryfallId:card,quantity:2},201,'increment'),'increment');check(d,{'increment quantity':x=>line(x,'main').quantity===5});
  d=parity(req('POST',base,{scryfallId:card,section:'sideboard',quantity:2},201,'add sideboard'),'sideboard');const side=line(d,'sideboard').id;
  d=parity(req('PATCH',base+'/'+side,{section:'main'},200,'merge'),'merge');check(d,{'merged quantities':x=>x.cards.length===1&&line(x,'main').quantity===7});
  req('PATCH',base,{cards:[{deckCardId:main,quantity:99},{deckCardId:'missing',quantity:1}]},404,'rollback');check(http.get(api+'/decks/'+id,p),{'rollback preserved':r=>line(r.json('deck'),'main').quantity===7});
  d=parity(req('PATCH',base+'/'+main,{quantity:0},200,'single clamp'),'clamp');check(d,{'single quantity min':x=>line(x,'main').quantity===1});
  d=parity(req('PUT','/decks/'+id+'/commanders',{cards:[{deckCardId:main},{scryfallId:second}]},200,'two commanders'),'commanders');check(d,{'two commanders':x=>x.commanders.length===2&&line(x,'commander').id===main});
  req('PUT','/decks/'+id+'/commanders',{cards:[{scryfallId:card},{scryfallId:second},{scryfallId:card}]},400,'commander max');
  d=parity(req('PUT','/decks/'+id+'/commanders',{cards:[{scryfallId:card}]},200,'demote'),'demote');check(d,{'demoted commander':x=>x.commanders.length===1&&line(x,'main',second).quantity===1});
  const print=req('GET',base+'/'+main+'/printings',null,200,'printings');const phpPrint=http.get(api+base+'/'+main+'/printings',p);check(print,{'printings parity':r=>eq(r.json(),phpPrint.json())});
  const alternative=print.json('data').find(c=>c.scryfallId!==card);check(print,{'alternative exists':()=>!!alternative});if(alternative){d=parity(req('PATCH',base+'/'+main+'/printing',{scryfallId:alternative.scryfallId},200,'change printing'),'printing');check(d,{'printing selected':x=>x.commanders[0].scryfallId===alternative.scryfallId});}
  req('PATCH',base+'/'+main+'/printing',{scryfallId:second},422,'reject inequivalent');req('PATCH',base+'/'+main,{section:'invalid'},400,'invalid section');req('POST',base,{name:'Island'},409,'ambiguous');req('POST',base,{scryfallId:card},404,'foreign deck',other);
  d=parity(req('PATCH',base,{cards:[{deckCardId:line(d,'main',second).id,quantity:0}]},200,'bulk delete'),'bulk delete');check(d,{'removed zero':x=>x.cards.length===1});
  d=parity(req('DELETE',base+'/'+main,null,200,'delete line'),'delete line');check(d,{'empty deck':x=>x.cards.length===0&&x.commanders.length===0});
 }finally{if(id)http.del(api+'/decks/'+id,null,p);}
}
