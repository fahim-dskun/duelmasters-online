import test from 'node:test';
import assert from 'node:assert/strict';
import { cardImageUrl, setCardImageBase } from '../packages/duel-interface/dist/cardImages.js';
test('card images use remote defaults or an explicitly selected local collection', () => {
  assert.equal(cardImageUrl('dm01-1'), 'https://scans.shobu.io/dm01-1.jpg');
  setCardImageBase('/card-images/');
  assert.equal(cardImageUrl('dm01-1'), '/card-images/dm01-1.jpg');
  assert.equal(cardImageUrl(''), '/card-images/backside.jpg');
  assert.equal(cardImageUrl('../x'), '/card-images/..%2Fx.jpg');
  setCardImageBase();
  assert.equal(cardImageUrl('dm01-1'), 'https://scans.shobu.io/dm01-1.jpg');
});
