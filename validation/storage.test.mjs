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
