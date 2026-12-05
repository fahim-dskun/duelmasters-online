import assert from 'node:assert/strict';
import { test } from 'node:test';
import fs from 'node:fs';
import vm from 'node:vm';
import { createRequire } from 'node:module';

const require = createRequire(new URL('../web/package.json', import.meta.url));
const ts = require('typescript');
const code = ts.transpileModule(
  fs.readFileSync(new URL('../web/src/deckCode.ts', import.meta.url), 'utf8'),
  { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } },
).outputText;

const exportsObj = {};
vm.runInNewContext(code, {
  exports: exportsObj,
  TextEncoder,
  TextDecoder,
  Uint8Array,
  btoa: (s) => Buffer.from(s, 'binary').toString('base64'),
  atob: (s) => Buffer.from(s, 'base64').toString('binary'),
});

const { encodeDeckCode, decodeDeckCode, formatPlainTextDeck } = exportsObj;

test('DM1 deck code roundtrip preserves deck name and 40 exact card UUIDs', () => {
  const sampleUids = Array.from({ length: 10 }, (_, i) =>
    `00000000-0000-4000-8000-0000000000${String(i).padStart(2, '0')}`,
  );
  const deck = sampleUids.flatMap((u) => [u, u, u, u]);
  const codeStr = encodeDeckCode('Mono Fire Rush V3', deck);
  assert.ok(codeStr.startsWith('DM1:'));
  const decoded = decodeDeckCode(codeStr);
  assert.equal(decoded.version, 1);
  assert.equal(decoded.name, 'Mono Fire Rush V3');
  assert.equal(decoded.cards.length, 40);
  assert.deepEqual([...decoded.cards].sort(), [...deck].sort());
});

test('DM1 codec validates card count, >4 copies, and malformed codes', () => {
  const uid = '00000000-0000-4000-8000-000000000001';
  assert.throws(() => encodeDeckCode('Too short', [uid]), /40 cards/);
  assert.throws(() => encodeDeckCode('Too many copies', Array(40).fill(uid)), /exceeds 4 copies/);
  assert.throws(() => decodeDeckCode('NOTDM1:abc'), /must start with DM1:/);
  assert.throws(() => decodeDeckCode('DM1:!!!invalid!!!'), /Unsupported|Corrupted|Invalid/);
});

test('formatPlainTextDeck outputs clean header and sorted quantities', () => {
  const uidA = '00000000-0000-4000-8000-000000000001';
  const uidB = '00000000-0000-4000-8000-000000000002';
  const cardMap = new Map([
    [uidA, { uid: uidA, name: 'Crimson Hammer', manaCost: 2 }],
    [uidB, { uid: uidB, name: 'Bolshack Dragon', manaCost: 6 }],
  ]);
  const text = formatPlainTextDeck('Starter', [uidB, uidA, uidA], cardMap);
  assert.equal(text, '# Starter\n2x Crimson Hammer\n1x Bolshack Dragon');
});
