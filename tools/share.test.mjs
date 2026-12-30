import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {test} from 'node:test';
import {runInNewContext} from 'node:vm';

const script = readFileSync(new URL('../internal/web/static/share.js', import.meta.url), 'utf8');
const credit = 'Archive only · Not playable · Super Mario Maker (Wii U)\n“Sky” by Mia\nhttps://maker.example/history/course/1234';
function page(navigator) {
  const buttons = {};
  const status = {};
  const text = {value: credit, focus() {}, select() { this.selected = true; }};
  const fields = {
    textarea: text,
    '[role="status"]': status,
    '.share-actions': {append(button) { buttons[button.textContent] = button; }},
  };
  const document = {
    querySelector: () => ({querySelector: key => fields[key]}),
    createElement: () => ({addEventListener(name, fn) { this[name] = fn; }}),
  };
  runInNewContext(script, {document, navigator});
  return {buttons, status, text};
}

test('sharing uses only the displayed course credit and never auto-sends', async () => {
  const calls = [];
  const {buttons} = page({share: async data => calls.push({...data})});
  assert.deepEqual(calls, []);
  await buttons['Share course'].click();
  assert.deepEqual(calls, [{text: credit}]);
});

test('cancellation is quiet and a denied share keeps copy available', async () => {
  let name = 'AbortError';
  let copied;
  const {buttons, status} = page({
    share: async () => { throw {name}; },
    clipboard: {writeText: async value => { copied = value; }},
  });
  const button = buttons['Share course'];
  await button.click();
  assert.equal(status.textContent, '');
  assert.equal(button.disabled, false);
  name = 'NotAllowedError';
  await button.click();
  assert.match(status.textContent, /Copy/);
  assert.equal(copied, undefined);
  await buttons['Copy course details'].click();
  assert.equal(copied, credit);
  assert.equal(status.textContent, 'Copied');
});

test('manual copy remains available without device sharing', async () => {
  assert.deepEqual(page({}).buttons, {});
  const {buttons, text} = page({clipboard: {writeText: async () => { throw Error(); }}});
  await buttons['Copy course details'].click();
  assert.equal(text.selected, true);
});
