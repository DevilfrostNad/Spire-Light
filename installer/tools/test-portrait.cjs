'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const test = require('node:test');
const html = fs.readFileSync(path.join(__dirname, '../compare/portrait.html'), 'utf8');

function page() {
  const button = value => ({
    value, attrs: {},
    setAttribute(k, v) { this.attrs[k] = v; }
  });
  const frame = {
    dataset: {},
    style: { setProperty(key, value) { this[key] = value; } }
  };
  const slider = { ...button('50'), parentElement: frame };
  const zoom = { value: 'full' }, bright = button('');
  const buttons = ['100', '50', '0'].map(button);
  const elements = { input: slider, '#zoom': zoom, '#bright': bright };
  const document = {
    querySelector(selector) {
      assert.ok(elements[selector], selector);
      return elements[selector];
    },
    querySelectorAll(selector) {
      assert.equal(selector, 'nav button');
      return buttons;
    }
  };
  vm.runInNewContext(html.match(/<script>([\s\S]*?)<\/script>/)[1], { document }, { timeout: 1000 });
  return { slider, buttons, zoom, bright, frame };
}

test('split stays on the viewport when the two pictures scale together', () => {
  assert.match(html, /<div id="before"><img [^>]+\{\{before\}\}[^>]*><\/div>/);
  assert.match(html, /#before\{clip-path:inset\(0 calc\(100% - var\(--cut\)\) 0 0\)/);
  assert.equal((html.match(/<img /g) || []).length, 2);
  for (const zone of ['face', 'collar']) {
    assert.ok(html.includes('figure[data-zoom="' + zone + '"] img{transform:scale(2)'));
  }
  assert.ok(html.includes('figure[data-bright="true"] img{filter:brightness(1.8)}'));
});

test('zoom and brightness are reversible and independent of the divider', () => {
  const { slider, buttons, zoom, bright, frame } = page();
  assert.equal(frame.style['--cut'], '50%');
  assert.equal(frame.dataset.zoom, 'full');
  assert.notEqual(frame.dataset.bright, 'true');
  slider.value = '32';
  slider.oninput();
  assert.equal(slider.attrs['aria-valuetext'], 'До 32 %, после 68 %');
  assert.ok(buttons.every(b => b.attrs['aria-pressed'] === 'false'));
  bright.onclick();
  for (const value of ['face', 'collar', 'full']) {
    zoom.value = value;
    zoom.onchange();
    assert.equal(frame.dataset.zoom, value);
    assert.equal(frame.dataset.bright, 'true');
    assert.equal(frame.style['--cut'], '32%');
  }
  for (const b of buttons) {
    b.onclick();
    assert.equal(frame.style['--cut'], b.value + '%');
    assert.deepEqual(buttons.filter(x => x.attrs['aria-pressed'] === 'true'), [b]);
    assert.equal(bright.attrs['aria-pressed'], 'true');
  }
  bright.onclick();
  assert.equal(bright.attrs['aria-pressed'], 'false');
  assert.equal(frame.dataset.bright, 'false');
  assert.equal(slider.value, '0');
});
