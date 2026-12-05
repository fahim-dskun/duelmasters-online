import test from 'node:test';
import assert from 'node:assert/strict';
import {
  battleEventToEffectAndSounds,
  boardEffects,
  manaEffects,
  spellEffect,
  soundEffectsFromChat,
  soundEffectsFromState,
  cardCivilizations,
  BattleAudio,
  getBattleAudioVolume,
  playBotAddSound,
  playDeckCodeSound,
  playLobbyNotifySound,
  playTutorialCompleteSound,
  playUiClickSound,
  setBattleAudioMuted,
  setBattleAudioVolume,
} from '../packages/duel-interface/dist/battleEffects.js';
const card = (id, civ = 'water', civs = undefined) => ({virtualId: id, uid: id, name: `Creature ${id}`, civilization: civ, ...(civs ? {civilizations: civs} : {}), flags: 0});
const player = (username, playzone = []) => ({username, playzone, graveyard: [], manazone: [], hand: [], shieldzone: [], shieldMap: {}, color: '#abc', deck: 30, handCount: 0});
const snapshot = () => ({me:player('Alpha',[card('a')]),opponent:player('Bravo',[card('b')]),teammate:player('Charlie'),otherOpponent:player('Delta'),myTurn:true,teamDuel:true,spectator:false});
test('unchanged state, tap, bounce and evolution base removal are silent', () => {
  const before=snapshot(), after=structuredClone(before);
  assert.deepEqual(boardEffects(before, after),[]);
  after.me.playzone[0].flags=1;
  assert.deepEqual(boardEffects(before, after),[]);
  after.me.hand.push(after.me.playzone.pop());
  assert.deepEqual(boardEffects(before,after),[]);
  after.me.hand=[];
  assert.deepEqual(boardEffects(before,after),[]);
});
test('field entry and graveyard death detected for every seat; one event per ID', () => {
  const before=snapshot(),after=structuredClone(before);
  after.me.playzone.push(card('s1'));after.teammate.playzone.push(card('s2'));after.otherOpponent.playzone.push(card('s3'));
  after.opponent.graveyard.push(after.opponent.playzone.pop());
  assert.deepEqual(boardEffects(before,after).map(e=>[e.kind,e.player,e.card.virtualId]),[['summon','Alpha','s1'],['death','Bravo','b'],['summon','Charlie','s2'],['summon','Delta','s3']]);
  assert.deepEqual(boardEffects(after,structuredClone(after)),[]);
});
test('mana and shield redirects are not classified as ordinary graveyard deaths',()=>{
  const before=snapshot(),after=structuredClone(before);after.me.manazone.push(after.me.playzone.pop());after.opponent.shieldzone.push(after.opponent.playzone.pop());
  assert.deepEqual(boardEffects(before,after),[]);
});
test('spell event accepts server cast logs, rejects player chat and non-cast logs',()=>{
  const state=snapshot(),msg={header:'chat',sender:'Server_3',color:'#ccc',message:'Bravo casted the spell Crystal Burst'};
  assert.deepEqual(spellEffect(state,msg),{kind:'spell',player:'Bravo',name:'Crystal Burst'});
  assert.equal(spellEffect(state,{...msg,sender:'Bravo'}),undefined);
  assert.equal(spellEffect(state,{...msg,color:'#abc'}),undefined);
  assert.equal(spellEffect(state,{...msg,message:'Bravo drew 1 card'}),undefined);
  assert.equal(spellEffect(state,{...msg,message:'Unknown casted the spell Crystal Burst'}),undefined);
});
test('audio cues are distinct, rate-limited, and creature destruction plays a sound',()=>{
  const calls=[];let ctx;
  class FakeContext {
    state='running';currentTime=1;destination={};constructor(){ctx=this;}
    createOscillator(){return {frequency:{setValueAtTime:(f)=>calls.push(f),exponentialRampToValueAtTime(){}},connect(){},disconnect(){},start(){},stop(){}};}
    createGain(){return {gain:{setValueAtTime(){},exponentialRampToValueAtTime(){}},connect(){},disconnect(){}};}
    close(){this.state='closed';return Promise.resolve();}
  }
  globalThis.window={AudioContext:FakeContext};
  const audio=new BattleAudio();audio.play('summon');assert.deepEqual(calls,[]);
  audio.unlock();audio.play('summon');audio.play('summon');audio.play('spell');audio.play('death');
  assert.deepEqual(calls,[155,330,523,784,145,220]);
  ctx.currentTime=2;audio.play('summon');assert.deepEqual(calls,[155,330,523,784,145,220,155,330]);
  audio.close();assert.equal(ctx.state,'closed');delete globalThis.window;
});
test('soundEffectsFromChat and soundEffectsFromState detect draw, discard, mana and exclude cast spells',()=>{
  const before=snapshot();
  before.me.hand=[card('h1'),card('h2')];
  before.me.handCount=2;
  before.opponent.handCount=2;

  assert.deepEqual(
    soundEffectsFromChat(before,{header:'chat',sender:'Server_1',color:'#ccc',message:'Alpha drew 1 card'}),
    [{kind:'draw',player:'Alpha'}],
  );
  assert.deepEqual(
    soundEffectsFromChat(before,{header:'chat',sender:'Server_3',color:'#ccc',message:"Ghost Touch was discarded from Bravo's hand by Alpha"}),
    [{kind:'discard',player:'Bravo'}],
  );

  // Mana charge detection
  const afterMana=structuredClone(before);
  afterMana.me.manazone.push(afterMana.me.hand.pop());
  afterMana.me.handCount=1;
  assert.deepEqual(soundEffectsFromState(before,afterMana),[{kind:'mana',player:'Alpha'}]);
  assert.deepEqual(soundEffectsFromState(before,afterMana,{skipManaPlayers:new Set(['Alpha'])}),[]);

  const manaFx=manaEffects(before,afterMana);
  assert.equal(manaFx.length,1);
  assert.equal(manaFx[0].kind,'mana');
  assert.equal(manaFx[0].player,'Alpha');
  assert.equal(manaFx[0].card?.virtualId,'h2');
  assert.deepEqual(manaFx[0].civilizations,['water']);
  assert.deepEqual(manaEffects(afterMana,structuredClone(afterMana)),[]);

  // Cast spell moved to graveyard is NOT classified as a discard when cast count matches
  const afterSpell=structuredClone(before);
  afterSpell.me.graveyard.push(afterSpell.me.hand.pop());
  afterSpell.me.handCount=1;
  assert.deepEqual(soundEffectsFromState(before,afterSpell,{castSpellCounts:new Map([['Alpha',1]])}),[]);
  assert.deepEqual(soundEffectsFromState(before,afterSpell),[{kind:'discard',player:'Alpha'}]);

  // Fallback draw detection
  const afterDraw=structuredClone(before);
  afterDraw.opponent.deck-=1;
  afterDraw.opponent.handCount+=1;
  assert.deepEqual(soundEffectsFromState(before,afterDraw),[{kind:'draw',player:'Bravo'}]);
  assert.deepEqual(soundEffectsFromState(before,afterDraw,{skipDrawPlayers:new Set(['Bravo'])}),[]);
});
test('synthesized audio supports lobby events, draw/discard/mana, and all civilizations including multicolored',()=>{
  const oscCalls=[];
  const noiseCalls=[];
  let ctx;
  class RichFakeContext {
    state='running';currentTime=1;sampleRate=44100;destination={};constructor(){ctx=this;}
    createOscillator(){return {type:'sine',frequency:{setValueAtTime:(f,t)=>oscCalls.push([f,t]),exponentialRampToValueAtTime(){}},connect(){},disconnect(){},start(){},stop(){}};}
    createGain(){return {gain:{setValueAtTime(){},exponentialRampToValueAtTime(){}},connect(){},disconnect(){}};}
    createBiquadFilter(){return {type:'bandpass',frequency:{setValueAtTime:(f,t)=>noiseCalls.push([f,t]),exponentialRampToValueAtTime(){}},Q:{setValueAtTime(){}},connect(){},disconnect(){}};}
    createBuffer(ch,len,sr){return {sampleRate:sr,getChannelData:()=>new Float32Array(len)};}
    createBufferSource(){return {buffer:null,connect(){},disconnect(){},start(){},stop(){}};}
    close(){this.state='closed';return Promise.resolve();}
  }
  globalThis.window={AudioContext:RichFakeContext};
  const audio=new BattleAudio();
  audio.unlock();

  for (const kind of [
    'room_create',
    'room_join',
    'rps_swoosh',
    'draw',
    'discard',
    'mana',
    'death',
    'shield_break',
    'attack_blocked',
    'combat',
    'player_defeated',
    'victory',
    'defeat',
    'turn_start',
    'ui_click',
    'deck_add',
    'deck_remove',
    'deck_save',
  ]) {
    ctx.currentTime+=1;
    const beforeOsc=oscCalls.length,beforeNoise=noiseCalls.length;
    audio.play(kind);
    assert.ok(oscCalls.length>beforeOsc || noiseCalls.length>beforeNoise, `expected audio nodes for ${kind}`);
  }

  for (const civ of ['fire','water','nature','light','darkness']) {
    ctx.currentTime+=1;
    const beforeOsc=oscCalls.length;
    audio.play('summon',{civilizations:[civ]});
    assert.ok(oscCalls.length>beforeOsc, `expected summon oscillator tones for ${civ}`);

    ctx.currentTime+=1;
    const beforeSpell=oscCalls.length;
    audio.play('spell',{civilizations:[civ]});
    assert.ok(oscCalls.length>beforeSpell, `expected spell oscillator tones for ${civ}`);

    ctx.currentTime+=1;
    const beforeMana=oscCalls.length;
    audio.play('mana',{civilizations:[civ]});
    assert.ok(oscCalls.length>beforeMana, `expected mana oscillator tones for ${civ}`);
  }

  // Multicolored card staggers each civilization layer (+0.045s offset)
  ctx.currentTime+=1;
  const multiStart=ctx.currentTime;
  const beforeMulti=oscCalls.length;
  audio.play('summon',{civilizations:['fire','nature']});
  const addedTimes=oscCalls.slice(beforeMulti).map(([,t])=>t);
  assert.ok(addedTimes.some(t=>Math.abs(t-multiStart)<0.001));
  assert.ok(addedTimes.some(t=>Math.abs(t-(multiStart+0.045))<0.001));
  assert.deepEqual(cardCivilizations(card('m','fire',['fire','nature','fire'])),['fire','nature']);

  audio.close();
  delete globalThis.window;
});

test('battleEventToEffectAndSounds maps spell_cast, shield_break, attack_blocked, combat, and player_defeated',()=>{
  const spellRes = battleEventToEffectAndSounds({
    header: 'battle_event',
    kind: 'spell_cast',
    player: 'Alpha',
    card: { virtualId: 'sp1', uid: 'u1', name: 'Flameburst', civilization: 'fire', civilizations: ['fire', 'light'] },
  });
  assert.equal(spellRes.effect?.kind, 'spell');
  assert.deepEqual(spellRes.effect?.civilizations, ['fire', 'light']);
  assert.deepEqual(spellRes.sounds, [{ kind: 'spell', player: 'Alpha', civilizations: ['fire', 'light'] }]);

  const shieldRes = battleEventToEffectAndSounds({
    header: 'battle_event',
    kind: 'shield_break',
    player: 'Bravo',
    count: 2,
    cardIds: ['s1', 's2'],
  });
  assert.equal(shieldRes.effect?.kind, 'shield_break');
  assert.equal(shieldRes.effect?.count, 2);
  assert.deepEqual(shieldRes.sounds, [{ kind: 'shield_break', player: 'Bravo' }]);

  const blockRes = battleEventToEffectAndSounds({
    header: 'battle_event',
    kind: 'attack_blocked',
    player: 'Bravo',
    targetPlayer: 'Alpha',
    card: { virtualId: 'b1', name: 'Gran Gure' },
    targetCard: { virtualId: 'a1', name: 'Bolshack' },
    blocked: true,
  });
  assert.equal(blockRes.effect?.kind, 'attack_blocked');
  assert.deepEqual(blockRes.sounds, [{ kind: 'attack_blocked', player: 'Bravo' }]);

  const combatRes = battleEventToEffectAndSounds({
    header: 'battle_event',
    kind: 'combat',
    player: 'Alpha',
    targetPlayer: 'Bravo',
    card: { virtualId: 'a1', name: 'Bolshack' },
    targetCard: { virtualId: 'd1', name: 'Defender' },
    blocked: false,
  });
  assert.equal(combatRes.effect?.kind, 'combat');
  assert.deepEqual(combatRes.sounds, [{ kind: 'combat', player: 'Alpha' }]);

  const defeatedRes = battleEventToEffectAndSounds({
    header: 'battle_event',
    kind: 'player_defeated',
    player: 'Bravo',
    reason: 'Bravo was knocked out!',
  });
  assert.equal(defeatedRes.effect?.kind, 'player_defeated');
  assert.deepEqual(defeatedRes.sounds, [{ kind: 'player_defeated', player: 'Bravo' }]);
});

test('suspended AudioContext resumes before playing ui_click and respects mute', async ()=>{
  const oscCalls=[];
  class SuspendedContext {
    state='suspended';currentTime=1;sampleRate=44100;destination={};
    resume(){this.state='running';return Promise.resolve();}
    createOscillator(){return {type:'sine',frequency:{setValueAtTime:(f)=>oscCalls.push(f),exponentialRampToValueAtTime(){}},connect(){},disconnect(){},start(){},stop(){}};}
    createGain(){return {gain:{setValueAtTime(){},exponentialRampToValueAtTime(){}},connect(){},disconnect(){}};}
    close(){this.state='closed';return Promise.resolve();}
  }
  globalThis.window={AudioContext:SuspendedContext};
  const storage = new Map();
  globalThis.localStorage={getItem:(k)=>storage.get(k)??null,setItem:(k,v)=>storage.set(k,v)};

  const audio=new BattleAudio();
  audio.unlock();
  audio.play('ui_click');
  await new Promise((r)=>setTimeout(r,10));
  assert.ok(oscCalls.length>=2, 'expected ui_click tones after resume');

  setBattleAudioMuted(true);
  const beforeMute=oscCalls.length;
  playUiClickSound();
  await new Promise((r)=>setTimeout(r,10));
  assert.equal(oscCalls.length, beforeMute, 'expected mute to silence playUiClickSound');

  setBattleAudioMuted(false);
  audio.close();
  delete globalThis.window;
  delete globalThis.localStorage;
});

test('V2.8 card_select, card_deselect, card_preview audio cues rate-limit and respect mute', ()=>{
  const oscCalls=[];
  let ctx;
  class FakeContext {
    state='running';currentTime=1;sampleRate=44100;destination={};constructor(){ctx=this;}
    createOscillator(){return {type:'sine',frequency:{setValueAtTime:(f)=>oscCalls.push(f),exponentialRampToValueAtTime(){}},connect(){},disconnect(){},start(){},stop(){}};}
    createGain(){return {gain:{setValueAtTime(){},exponentialRampToValueAtTime(){}},connect(){},disconnect(){}};}
    createBuffer(){return {getChannelData:()=>new Float32Array(22050),sampleRate:44100};}
    createBufferSource(){return {buffer:null,connect(){},disconnect(){},start(){},stop(){},onended:null};}
    createBiquadFilter(){return {type:'bandpass',frequency:{setValueAtTime(){},exponentialRampToValueAtTime(){}},Q:{setValueAtTime(){}},connect(){},disconnect(){}};}
    close(){this.state='closed';return Promise.resolve();}
  }
  globalThis.window={AudioContext:FakeContext};
  const audio=new BattleAudio();
  audio.unlock();
  audio.play('card_select');
  audio.play('card_select'); // rate-limited at same timestamp
  audio.play('card_deselect');
  audio.play('card_preview');
  assert.deepEqual(oscCalls,[560,1120,620,480]);
  ctx.currentTime=1.2;
  audio.play('card_select');
  assert.deepEqual(oscCalls,[560,1120,620,480,560,1120]);
  audio.close();
  delete globalThis.window;
});

test('V3.0 volume persistence, bot, deck code, tutorial, and lobby cues respect mute and rate limits', ()=>{
  const oscCalls=[];
  const gainValues=[];
  const storage = new Map();
  globalThis.localStorage={getItem:(k)=>storage.get(k)??null,setItem:(k,v)=>storage.set(k,String(v))};

  assert.equal(getBattleAudioVolume(), 0.75);
  assert.equal(setBattleAudioVolume(0.4), 0.4);
  assert.equal(storage.get('dm.volume.v1'), '0.4');
  assert.equal(setBattleAudioVolume(2.0), 1);

  class FakeContext {
    state='running';currentTime=1;sampleRate=44100;destination={};
    createOscillator(){return {type:'sine',frequency:{setValueAtTime:(f)=>oscCalls.push(f),exponentialRampToValueAtTime(){}},connect(){},disconnect(){},start(){},stop(){}};}
    createGain(){return {gain:{setValueAtTime:(v)=>gainValues.push(v),exponentialRampToValueAtTime(v){gainValues.push(v);}},connect(){},disconnect(){}};}
    createBuffer(){return {getChannelData:()=>new Float32Array(22050),sampleRate:44100};}
    createBufferSource(){return {buffer:null,connect(){},disconnect(){},start(){},stop(){},onended:null};}
    createBiquadFilter(){return {type:'bandpass',frequency:{setValueAtTime(){},exponentialRampToValueAtTime(){}},Q:{setValueAtTime(){}},connect(){},disconnect(){}};}
    close(){this.state='closed';return Promise.resolve();}
  }
  globalThis.window={AudioContext:FakeContext};

  setBattleAudioMuted(false);
  setBattleAudioVolume(0.5);
  playBotAddSound();
  playDeckCodeSound(true);
  playTutorialCompleteSound();
  playLobbyNotifySound();
  assert.ok(oscCalls.length >= 6, 'expected V3.0 cues to emit Web Audio tones');
  assert.ok(gainValues.some((v) => v > 0 && v < 0.06), 'expected gain scaled by volume preference');

  const countBeforeMute = oscCalls.length;
  setBattleAudioMuted(true);
  playDeckCodeSound(false);
  assert.equal(oscCalls.length, countBeforeMute, 'mute should silence V3.0 helpers');

  setBattleAudioMuted(false);
  delete globalThis.window;
  delete globalThis.localStorage;
});
