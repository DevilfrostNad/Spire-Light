'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const test = require('node:test');
const html = fs.readFileSync(path.join(__dirname, '../compare/portrait.html'), 'utf8');

function page(mask = '', hasCanvas = true) {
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
  const difference = button(''), draws = [];
  const context = {
    createImageData(width, height) {
      return { width, height, data: new Uint8ClampedArray(width * height * 4) };
    },
    putImageData(image, x, y) { draws.push({ ...image, x, y }); }
  };
  const overlay = {
    hidden: true,
    dataset: { region: '400 96 480 528', mask },
    getContext(type) {
      assert.equal(type, '2d');
      return hasCanvas ? context : null;
    }
  };
  const elements = { input: slider, '#zoom': zoom, '#bright': bright, '#difference': difference, '#overlay': overlay };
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
  vm.runInNewContext(html.match(/<script>([\s\S]*?)<\/script>/)[1], { document, atob }, { timeout: 1000 });
  return { slider, buttons, zoom, bright, frame, difference, overlay, draws };
}

test('split stays on the viewport when the two pictures scale together', () => {
  assert.match(html, /<div id="before"><img [^>]+\{\{before\}\}[^>]*><\/div>/);
  assert.match(html, /#before\{clip-path:inset\(0 calc\(100% - var\(--cut\)\) 0 0\)/);
  assert.equal((html.match(/<img /g) || []).length, 2);
  for (const zone of ['face', 'collar']) {
    assert.ok(html.includes('figure[data-zoom="' + zone + '"] :is(img,canvas){transform:scale(2)'));
  }
  assert.ok(html.includes('<body data-portrait="{{portrait}}">'));
  assert.ok(html.includes('body[data-portrait="carth-hair"] figure[data-zoom="collar"] :is(img,canvas){transform:scale(4);transform-origin:49% 11%}'));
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

test('difference mask covers the counted pixels on both sides without moving the divider', () => {
  assert.match(html, /<button id="difference" aria-pressed="false" aria-controls="overlay" aria-describedby="difference-note">Показать различия<\/button>/);
  assert.match(html, /<canvas id="overlay" width="1280" height="720" hidden aria-hidden="true"/);
  assert.match(html, /canvas\{pointer-events:none\}/);
  const mask = Buffer.alloc(480 * 528 / 8);
  mask[0] = 0x81;
  mask[1] = 1;
  mask[59] = 0x80;
  mask[60] = 1;
  mask[mask.length - 60] = 1;
  mask[mask.length - 1] = 0x80;
  const { slider, buttons, zoom, bright, frame, difference, overlay, draws } = page(mask.toString('base64'));
  assert.equal(overlay.hidden, true);
  assert.equal(draws.length, 0);
  assert.ok(!difference.disabled);
  slider.value = '32';
  slider.oninput();
  bright.onclick();
  difference.onclick();
  assert.equal(difference.attrs['aria-pressed'], 'true');
  assert.equal(overlay.hidden, false);
  assert.equal(frame.style['--cut'], '32%');
  assert.equal(frame.dataset.bright, 'true');
  const { width, height, data, x, y } = draws[0];
  assert.deepEqual([x, y, width, height], [400, 96, 480, 528]);
  const points = [];
  for (let i = 0; i < width * height; i++) {
    if (data[4 * i + 3]) points.push([x + i % width, y + Math.floor(i / width)]);
  }
  assert.deepEqual(points, [[400, 96], [407, 96], [408, 96], [879, 96], [400, 97], [400, 623], [879, 623]]);
  for (const value of ['face', 'collar', 'full']) {
    zoom.value = value;
    zoom.onchange();
    for (const b of buttons) {
      b.onclick();
      assert.equal(overlay.hidden, false);
      assert.equal(frame.dataset.zoom, value);
      assert.equal(frame.style['--cut'], b.value + '%');
    }
  }
  difference.onclick();
  assert.equal(overlay.hidden, true);
  assert.equal(difference.attrs['aria-pressed'], 'false');
  assert.equal(slider.value, '0');
  assert.equal(frame.dataset.bright, 'true');
  difference.onclick();
  assert.equal(overlay.hidden, false);
  assert.equal(draws.length, 1);
});

test('no changed pixels or no 2D context leaves the ordinary comparison usable', () => {
  for (const state of [page(), page('AQ==', false)]) {
    const { difference, overlay, buttons, frame, draws } = state;
    if (!difference.disabled) difference.onclick();
    assert.equal(difference.disabled, true);
    assert.ok(difference.title);
    assert.equal(overlay.hidden, true);
    assert.equal(draws.length, 0);
    buttons[0].onclick();
    assert.equal(frame.style['--cut'], '100%');
  }
});
