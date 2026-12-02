// Runs against a disposable server (not an active public game).
import assert from 'node:assert/strict';
const base = process.env.GAME_URL || 'http://127.0.0.1:10000';
async function req(path, method='GET', body, token, expected=200) {
  const headers = {Origin: new URL(base).origin};
  if(body !== undefined) headers['Content-Type']='application/json';
  if(token) headers.Authorization=`Bearer ${token}`;
  const res=await fetch(base+path,{method,headers,body:body===undefined?undefined:JSON.stringify(body),signal:AbortSignal.timeout(15000)});
  const text=await res.text(); assert.equal(res.status,expected,`${method} ${path}: ${text.slice(0,200)}`);
  return text ? JSON.parse(text) : null;
}
const health=await req('/api/health'); assert.equal(health.webReady,true); assert.equal(health.localDev,false); assert.ok(health.cards>0);
const html=await fetch(base+'/'); assert.equal(html.status,200); const source=await html.text(); assert.match(source,/<div id="root">/);
for (const [,path] of source.matchAll(/(?:src|href)="(\/assets\/[^\"]+)"/g)) {const asset=await fetch(base+path); assert.equal(asset.status,200);}
assert.equal((await fetch(base+'/assets/missing-test.js')).status,404);
assert.equal((await fetch(base+'/api/health',{headers:{Origin:'https://untrusted.example'}})).status,403);
const cards=await req('/api/cards'); assert.equal(cards.length,health.cards); assert.ok(cards.some(c=>c.text?.length));
const deck=cards.slice(0,10).flatMap(c=>Array(4).fill(c.uid)); assert.equal(deck.length,40);
function connect(info) {
  const ws=new WebSocket(base.replace(/^http/,'ws')+'/ws/'+info.matchId+'?duelToken='+encodeURIComponent(info.duelToken));
  const ready=new Promise((resolve,reject)=>{
    const timer=setTimeout(()=>reject(new Error('No state update received')),15000);
    ws.addEventListener('open',()=>ws.send(JSON.stringify({header:'join_match'})));
    ws.addEventListener('message',e=>{const m=JSON.parse(e.data); if(m.header==='state_update'){clearTimeout(timer);resolve(m.state);}});
    ws.addEventListener('error',()=>{clearTimeout(timer);reject(new Error('WebSocket failed'));});
  });
  return {ws,ready};
}
for(const [mode,count] of [['1v1',2],['2v2',4]]) {
  // Creating a room returns HTTP 201; the remaining lobby operations return 200.
  const host=await req('/api/rooms','POST',{username:'Smoke Host',deck,mode},undefined,201);
  const path='/api/rooms/'+host.room.id; const players=[host];
  assert.equal((await fetch(base+'/room/'+host.room.id)).status,200);
  for(let i=1;i<count;i++) players.push(await req(path+'/join','POST',{username:'Smoke Player '+i,deck}));
  await req(path+'/start','POST',undefined,players[1].token,403);
  const room=await req(path+'/start','POST',undefined,host.token); assert.equal(room.started,true);
  const tokens=await Promise.all(players.map(p=>req(path+'/token','POST',undefined,p.token)));
  tokens.push(await req(path+'/spectate','POST'));
  const connections=tokens.map(connect);
  try {
    const states=await Promise.all(connections.map(c=>c.ready));
    assert.equal(states.at(-1).spectator,true);
    assert.equal(Boolean(states[0].teamDuel),mode==='2v2');
    console.log('PASS',mode,'room, deck, tokens, player and spectator WebSockets');
  } finally { for(const c of connections) c.ws.close(); }
}
console.log('PASS hosted UI, health, assets and origin checks');
