import assert from 'node:assert/strict';
import {test} from 'node:test';
import fs from 'node:fs';
import vm from 'node:vm';
import {createRequire} from 'node:module';
const require = createRequire(new URL('../web/package.json', import.meta.url));
const ts = require('typescript');
const code = ts.transpileModule(fs.readFileSync(new URL('../web/src/storage.ts', import.meta.url),'utf8'), {compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}}).outputText;
function browser(data = new Map()) {
  const exports = {};
  const localStorage = {getItem:key=>data.get(key)??null,setItem:(key,value)=>data.set(key,String(value)),removeItem:key=>data.delete(key)};
  vm.runInNewContext(code,{exports,localStorage});
  return {storage:exports,data};
}
test('nickname, avatar, decks and active deck survive reload but are isolated per storage profile',()=>{
  const a=browser(); const deck={id:'deck-a',name:'Test',cards:Array(40).fill('card')};
  a.storage.saveNickname('Alice'); a.storage.saveAvatar('crimson-blaze'); a.storage.saveDecks([deck]); a.storage.saveActiveDeckId(deck.id);
  const reload=browser(a.data).storage;
  assert.equal(reload.loadNickname(),'Alice');
  assert.equal(reload.loadAvatar(),'crimson-blaze');
  assert.equal(reload.loadActiveDeckId(),'deck-a');
  assert.equal(JSON.stringify(reload.loadPrimaryDeck()),JSON.stringify(deck));
  const other=browser().storage;
  assert.equal(other.loadNickname(),'');
  assert.equal(other.loadAvatar(),'default');
  assert.equal(other.loadPrimaryDeck(),null);
  assert.deepEqual([...a.data.keys()].sort(),['dm.activeDeck.v1','dm.avatar.v1','dm.decks.v1','dm.nickname.v1']);
  a.data.clear(); assert.equal(reload.loadNickname(),''); assert.equal(reload.loadAvatar(),'default'); assert.equal(reload.loadPrimaryDeck(),null);
});
test('malformed or unavailable storage is handled without crashing',()=>{
  const a=browser(new Map([['dm.decks.v1','bad JSON'],['dm.avatar.v1','invalid avatar!!']]));
  assert.equal(a.storage.loadDecks().length,0);
  assert.equal(a.storage.loadAvatar(),'default');
  const exports={}; vm.runInNewContext(code,{exports,localStorage:{getItem(){throw Error('blocked')},setItem(){throw Error('blocked')}}});
  assert.equal(exports.loadNickname(),''); assert.equal(exports.loadAvatar(),'default'); assert.equal(exports.loadDecks().length,0);
  assert.doesNotThrow(()=>exports.saveNickname('Alice')); assert.doesNotThrow(()=>exports.saveAvatar('crimson-blaze')); assert.doesNotThrow(()=>exports.saveDecks([]));
});

test('V3.0 guest history retains max 10 newest-first, separates stats, excludes tutorial/no_contest, and preserves stats on clear', ()=>{
  const a=browser();
  for (let i=1;i<=12;i+=1) {
    a.storage.recordGuestMatchResult({
      matchId: `m-${i}`,
      format: '1v1',
      category: 'bot_beginner',
      outcomeType: 'normal',
      personalResult: 'victory',
      participantsSummary: [],
      startedAt: new Date(1700000000000 + i*1000).toISOString(),
      endedAt: new Date(1700000005000 + i*1000).toISOString(),
    });
  }
  const hist = a.storage.loadGuestHistory();
  assert.equal(hist.length, 10);
  assert.equal(hist[0].matchId, 'm-12');
  assert.equal(hist[9].matchId, 'm-3');

  // Tutorial and No Contest matches must NOT count toward stats.
  a.storage.recordGuestMatchResult({
    matchId: 'tut-1',
    format: '1v1',
    category: 'tutorial',
    outcomeType: 'normal',
    personalResult: 'victory',
    participantsSummary: [],
    startedAt: new Date().toISOString(),
    endedAt: new Date().toISOString(),
  });
  a.storage.recordGuestMatchResult({
    matchId: 'nc-1',
    format: '1v1',
    category: 'pvp_1v1',
    outcomeType: 'no_contest',
    personalResult: 'no_contest',
    participantsSummary: [],
    startedAt: new Date().toISOString(),
    endedAt: new Date().toISOString(),
  });

  const statsBeforeClear = a.storage.loadGuestStats();
  const botStat = statsBeforeClear.find((s)=>s.category==='bot_beginner');
  assert.equal(botStat.wins, 12);
  assert.equal(statsBeforeClear.find((s)=>s.category==='tutorial'), undefined);
  assert.equal(statsBeforeClear.find((s)=>s.category==='pvp_1v1'), undefined);

  a.storage.clearGuestHistory();
  assert.equal(a.storage.loadGuestHistory().length, 0);
  assert.equal(a.storage.loadGuestStats().find((s)=>s.category==='bot_beginner').wins, 12);

  // Tutorial lesson persistence
  a.storage.saveGuestTutorialLesson('setup-shields', true);
  assert.equal(a.storage.loadGuestTutorialProgress()['setup-shields'].completed, true);
});
