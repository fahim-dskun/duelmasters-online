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
const health=await req('/api/health'); assert.equal(health.version,"1.0.0-beta.1"); assert.equal(health.webReady,true); assert.equal(health.localDev,false); assert.ok(health.cards>0);
const html=await fetch(base+'/'); assert.equal(html.status,200); const source=await html.text(); assert.match(source,/<div id="root">/);
for (const [,path] of source.matchAll(/(?:src|href)="(\/assets\/[^\"]+)"/g)) {const asset=await fetch(base+path); assert.equal(asset.status,200);}
assert.equal((await fetch(base+'/assets/missing-test.js')).status,404);
const favicon=await fetch(base+'/favicon.svg?v=1'); assert.equal(favicon.status,200); assert.match(favicon.headers.get('content-type'),/image\/svg\+xml/); assert.match(source,/favicon\.svg/);
const og=await fetch(base+'/og-banner.png?v=1'); assert.equal(og.status,200); assert.match(og.headers.get('content-type'),/image\/png/); assert.match(source,/og:image/);
assert.equal((await fetch(base+'/api/health',{headers:{Origin:'https://untrusted.example'}})).status,403);
const cards=await req('/api/cards'); assert.equal(cards.length,health.cards); assert.ok(cards.some(c=>c.text?.length));
const authMe=await req('/api/auth/me'); assert.equal(authMe.user ?? null, null);
const premade=await req('/api/decks/templates'); assert.equal(premade.length,11); assert.ok(premade.every(t=>Array.isArray(t.cards)&&t.cards.length===40));
const encoded=await req('/api/decks/code/encode','POST',{name:premade[0].name,cards:premade[0].cards}); assert.ok(encoded.code.startsWith('DM1:'));
const decoded=await req('/api/decks/code/decode','POST',{code:encoded.code}); assert.equal(decoded.cards.length,40); assert.equal(decoded.name,premade[0].name);
const tut=await req('/api/tutorial/start','POST',{lessonId:'mana-charging',username:'SmokeLearner'},undefined,201); assert.ok(tut.matchId&&tut.duelToken&&tut.lessonId==='mana-charging');
{ const tws=connect(tut); await tws.waitFor(m=>m.header==='state_update'&&m.state.isTutorial===true); tws.ws.close(); }
const deck=cards.slice(0,10).flatMap(c=>Array(4).fill(c.uid)); assert.equal(deck.length,40);
function connect(info) {
  const ws=new WebSocket(base.replace(/^http/,'ws')+'/ws/'+info.matchId+'?duelToken='+encodeURIComponent(info.duelToken));
  const messages=[];
  ws.addEventListener('open',()=>ws.send(JSON.stringify({header:'join_match'})));
  ws.addEventListener('message',e=>messages.push(JSON.parse(e.data)));
  const send=(data)=>ws.send(JSON.stringify(data));
  async function waitFor(predicate, timeout=20000) {
    const until=Date.now()+timeout;
    while(Date.now()<until) {
      const found=messages.find(predicate); if(found) return found;
      if(ws.readyState===WebSocket.CLOSED) throw new Error('Socket closed before expected message');
      await new Promise(r=>setTimeout(r,25));
    }
    throw new Error('Expected WebSocket message missing; received: '+messages.map(m=>m.header).slice(-15).join(','));
  }
  return {ws,messages,send,waitFor};
}
const opening=(phase,round)=>m=>m.header==='opening'&&m.phase===phase&&m.round===round;
const board=(id)=>m=>m.header==='state_update'&&m.state.turnId===id;
const choice=(c,phase,round,payload)=>c.send({header:'opening_choice',phase,round,...payload});
const defaultPub=await req('/api/rooms','POST',{username:'Default Public Smoke',mode:'1v1'},undefined,201);
assert.equal(defaultPub.room.public,true);
assert.equal(defaultPub.room.turnTimer,'default');
assert.equal(defaultPub.room.turnDurationSeconds,90);
assert.ok((await req('/api/rooms')).some(r=>r.id===defaultPub.room.id));
await req('/api/rooms/'+defaultPub.room.id+'/seat','DELETE',undefined,defaultPub.token,204);
const privateHost=await req('/api/rooms','POST',{username:'Private Smoke',mode:'1v1',public:false},undefined,201);
assert.equal(privateHost.room.public,false);
assert.ok(!(await req('/api/rooms')).some(r=>r.id===privateHost.room.id));
await req('/api/rooms/'+privateHost.room.id+'/seat','DELETE',undefined,privateHost.token,204);
for(const [mode,count] of [['1v1',2],['2v2',4]]) {
  // Creating a room returns HTTP 201; the remaining lobby operations return 200.
  const host=await req('/api/rooms','POST',{username:'Smoke Host',deck,mode,public:true,turnTimer:'turbo'},undefined,201);
  const path='/api/rooms/'+host.room.id; const players=[host];
  const listed=(await req('/api/rooms')).find(r=>r.id===host.room.id); assert.equal(listed.mode,mode); assert.equal(listed.maxPlayers,count); assert.equal(listed.playerCount,1); assert.equal(listed.turnTimer,'turbo'); assert.deepEqual(Object.keys(listed).sort(),['allowHumansReplaceBots','allowSpectators','botCount','createdAt','hostAvatar','humanCount','id','maxPlayers','maxSpectators','mode','name','playerCount','spectatorCount','turnDurationSeconds','turnTimer']);
  assert.equal((await fetch(base+'/room/'+host.room.id)).status,200);
  for(let i=1;i<count;i++) players.push(await req(path+'/join','POST',{username:'Smoke Player '+i,deck}));
  assert.ok(!(await req('/api/rooms')).some(r=>r.id===host.room.id));
  await req(path+'/start','POST',undefined,players[1].token,403);
  const room=await req(path+'/start','POST',undefined,host.token); assert.equal(room.started,true);
  const tokens=await Promise.all(players.map(p=>req(path+'/token','POST',undefined,p.token)));
  tokens.push(await req(path+'/spectate','POST'));
  const connections=tokens.map(connect);
  try {
    let reps=[1,2];
    if(mode==='2v2') {
      await Promise.all(connections.map(c=>c.waitFor(opening('nominate',1))));
      // Team A conflicts; Team B agrees to nominate B2. The latter's win
      // must still open with B1, preserving the original cyclic turn order.
      for(let i=0;i<count;i++) choice(connections[i],'nominate',1,{vote:i<2?i+1:4});
      const selected=await connections[0].waitFor(opening('choose',1));
      reps=selected.representatives;
      assert.ok([1,2].includes(reps[0])); assert.equal(reps[1],4);
      const nonRep=connections[reps[0]===1?1:0];
      choice(nonRep,'choose',1,{pick:'paper'}); // must be ignored
    }
    await Promise.all(connections.map(c=>c.waitFor(opening('choose',1))));
    const A=connections[reps[0]-1], B=connections[reps[1]-1];
    choice(A,'choose',1,{pick:'rock'});
    const locked=await B.waitFor(m=>opening('choose',1)(m)&&m.locked[0]);
    assert.equal(locked.pick,''); assert.deepEqual(locked.result,['','']);
    choice(A,'choose',1,{pick:'paper'}); // duplicate must not overwrite
    choice(B,'choose',1,{pick:'rock'});
    const draw=await connections[0].waitFor(opening('reveal',1));
    assert.equal(draw.winner,-1);assert.deepEqual(draw.result,['rock','rock']);
    await Promise.all(connections.map(c=>c.waitFor(opening('choose',2))));
    let round=2;
    if(mode==='1v1') {
      // Let B time out; A's choice stays locked and B receives a valid move.
      choice(A,'choose',round,{pick:'rock'});
      const auto=await A.waitFor(opening('reveal',round),15000);
      assert.equal(auto.result[0],'rock');assert.ok(['rock','paper','scissors'].includes(auto.result[1]));
      if(auto.winner===-1) { round++;await Promise.all(connections.map(c=>c.waitFor(opening('choose',round))));choice(A,'choose',round,{pick:'rock'});choice(B,'choose',round,{pick:'scissors'}); }
    } else {
      choice(A,'choose',round,{pick:'rock'});choice(B,'choose',round,{pick:'paper'});
    }
    const result=await connections[0].waitFor(opening('reveal',round));
    assert.ok(result.winner>=0);
    const states=(await Promise.all(connections.map(c=>c.waitFor(board(1))))).map(m=>m.state);
    assert.ok(connections[0].messages.some(m=>m.header==='chat'&&/Opening RPS/i.test(m.message)));
    assert.equal(states.at(-1).spectator,true);
    assert.equal(Boolean(states[0].teamDuel),mode==='2v2');
    const startSeat=result.winner===0?1:mode==='1v1'?2:3;
    assert.equal(states[0].activeSeat,startSeat);
    assert.ok(states[0].turnDeadline-states[0].serverNow<=60000 && states[0].turnDeadline-states[0].serverNow>55000);
    const order=mode==='1v1'?[1,2]:[1,3,2,4];
    const expectedNext=order[(order.indexOf(startSeat)+1)%order.length];
    if(mode==='1v1') {
      // Full real-time idle timeout, no client command.
      const next=await connections[0].waitFor(board(2),70000);
      assert.equal(next.state.activeSeat,expectedNext);
    } else {
      connections[startSeat-1].send({header:'end_turn',turnId:1});
      const next=await connections[0].waitFor(board(2)); assert.equal(next.state.activeSeat,expectedNext);
    }
    await Promise.all(connections.map(c=>c.waitFor(board(2))));
    connections[expectedNext-1].send({header:'end_turn',turnId:1}); // stale ID rejected
    await new Promise(r=>setTimeout(r,250)); assert.ok(!connections[0].messages.some(board(3)));
    connections[expectedNext-1].send({header:'end_turn',turnId:2});
    const next=await connections[0].waitFor(board(3));
    assert.equal(next.state.activeSeat,order[(order.indexOf(expectedNext)+1)%order.length]);
    console.log('PASS',mode,'room, RPS (tie/timeout/nomination), turn clock, stale commands and spectator WebSockets');
  } finally { for(const c of connections) c.ws.close(); }
}
console.log('PASS hosted UI, health, assets and origin checks');
