'use strict';

// Run the shipped codec, not a second implementation or the editor UI.
// All fixtures below are synthetic. No browser, game files or packages.
const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const { join } = require('node:path');
const { test } = require('node:test');
const vm = require('node:vm');

const html = readFileSync(join(__dirname, '..', 'mask-editor.html'), 'utf8');
const scripts = [...html.matchAll(/<script id="codec">([\s\S]*?)<\/script>/g)];
assert.equal(scripts.length, 1, 'Expected one standalone <script id="codec">');
const { decodeTexture, encodeMask } = vm.runInNewContext(
  scripts[0][1] + '\n;({decodeTexture, encodeMask})',
  { Uint8Array, Uint8ClampedArray, ArrayBuffer, DataView },
  { filename: 'mask-editor.html#codec', timeout: 2000 }
);

const red = [255, 0, 0, 255], green = [0, 255, 0, 255];
const blue = [0, 0, 255, 255], black = [0, 0, 0, 255];
const canvas = [red, green, blue, black];
const tga24 = Uint8Array.of(
  0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2, 0, 2, 0, 24, 0,
  255, 0, 0,  0, 0, 0,  // Bottom row, BGR
  0, 0, 255,  0, 255, 0
);

function tga(width, height, pixels, kind = 2, depth = 24, flags = 0) {
  const b = new Uint8Array(18 + pixels.length);
  const fields = new DataView(b.buffer);
  fields.setUint16(12, width, true);
  fields.setUint16(14, height, true);
  b[2] = kind;
  b[16] = depth;
  b[17] = flags;
  b.set(pixels, 18);
  return b;
}

function tpc(width, height, format, pixels, compressed = false) {
  const b = new Uint8Array(128 + pixels.length);
  const fields = new DataView(b.buffer);
  fields.setUint32(0, compressed ? pixels.length : 0, true);
  fields.setUint16(8, width, true);
  fields.setUint16(10, height, true);
  b[12] = format;
  b[13] = 1;
  b.set(pixels, 128);
  return b;
}

function check(bytes, isTPC, width, height, pixels) {
  const result = decodeTexture(bytes, isTPC);
  assert.equal(result.width, width);
  assert.equal(result.height, height);
  assert.ok(result.data instanceof Uint8ClampedArray);
  assert.deepEqual(result.data, new Uint8ClampedArray(pixels.flat()));
}

test('encodeMask writes a bottom-up 24-bit BGR TGA', () => {
  const data = new Uint8ClampedArray(canvas.flat());
  const encoded = encodeMask(2, 2, data);
  assert.ok(encoded instanceof Uint8Array);
  assert.deepEqual(encoded, tga24);
  assert.deepEqual(data, new Uint8ClampedArray(canvas.flat()));
  check(encoded, false, 2, 2, canvas);
});

test('encodeMask keeps the RGB values of transparent pixels and rejects mismatched lengths', () => {
  const rgba = new Uint8ClampedArray([32, 96, 224, 0]);
  const encoded = encodeMask(1, 1, rgba);
  assert.deepEqual(encoded.slice(18), Uint8Array.of(224, 96, 32));
  assert.throws(() => encodeMask(2, 1, rgba));
  assert.throws(() => encodeMask(1, 1, new Uint8ClampedArray(5)));
  assert.throws(() => encodeMask(0, 0, new Uint8ClampedArray(0)));
  assert.throws(() => encodeMask(4097, 1, new Uint8ClampedArray(4097 * 4)));
});

test('TGA BGR and BGRA follow KJK row order even when bit 5 is set', () => {
  check(tga24, false, 2, 2, canvas);
  const flagged = tga24.slice();
  flagged[17] = 0x20;
  check(flagged, false, 2, 2, canvas);
  check(tga(2, 2, [
    255, 0, 0, 30,  0, 0, 0, 255,
    0, 0, 255, 0,   0, 255, 0, 120
  ], 2, 32, 0x28), false, 2, 2, canvas);
});

test('TGA RLE accepts run and raw packets and consumes alpha in BGRA', () => {
  check(tga(2, 2, [
    0x81, 255, 0, 0,             // Two blue pixels
    0x01, 0, 0, 255, 0, 255, 0   // Two different pixels
  ], 10, 24, 0x20), false, 2, 2, [red, green, blue, blue]);
  check(tga(2, 2, [
    0x01, 255, 0, 0, 0, 0, 0, 0, 128,
    0x81, 0, 0, 255, 0
  ], 10, 32, 8), false, 2, 2, [red, red, blue, black]);
});

test('uncompressed TPC stores RGB or RGBA from the bottom row', () => {
  check(tpc(2, 2, 2, [
    0, 0, 255, 0, 0, 0, 255, 0, 0, 0, 255, 0
  ]), true, 2, 2, canvas);
  check(tpc(2, 2, 4, [
    0, 0, 255, 0, 0, 0, 0, 127,
    255, 0, 0, 10, 0, 255, 0, 50
  ]), true, 2, 2, canvas);
});

// RGB565 red, green. Every byte packs a row of four two-bit indices.
const bc1 = [0x00, 0xf8, 0xe0, 0x07, 0x00, 0x55, 0xaa, 0xff];
const row = color => Array(4).fill(color);
test('DXT1 decodes both RGB565 endpoints, interpolation and row order', () => {
  check(tpc(4, 4, 2, bc1, true), true, 4, 4, [
    ...row([85, 170, 0, 255]), ...row([170, 85, 0, 255]),
    ...row(green), ...row(red)
  ]);
});

test('DXT1 clips a partial block and makes transparent black opaque', () => {
  // Blue < red, so selector 3 is black. Index order within the row matters.
  const data = [0x1f, 0x00, 0x00, 0xf8, 0x04, 0x03, 0, 0];
  check(tpc(2, 2, 2, data, true), true, 2, 2, [black, blue, blue, red]);
});

test('DXT5 ignores alpha and always uses the four-colour palette', () => {
  const data = [
    0, 0, 0, 0, 0, 0, 0, 0, // Entire alpha block transparent
    0x1f, 0x00, 0x00, 0xf8, 0x00, 0x55, 0xaa, 0xff
  ];
  check(tpc(4, 4, 4, data, true), true, 4, 4, [
    ...row([170, 0, 85, 255]), ...row([85, 0, 170, 255]),
    ...row(red), ...row(blue)
  ]);
});

test('DXT5 reads a partial second block from a nonzero byte offset', () => {
  const block = [...new Uint8Array(8), ...bc1];
  const second = block.slice();
  second[12] = 1;
  const data = tpc(5, 1, 4, [...block, ...second], true);
  const larger = new Uint8Array(data.length + 7);
  larger.set(data, 7);
  check(larger.subarray(7), true, 5, 1, [...row(red), green]);
});

test('truncated headers and pixel streams are rejected', () => {
  const inputs = [
    [false, tga24.slice(0, 17)], [false, tga24.slice(0, -1)],
    [false, tga(1, 1, [0x80, 10, 20], 10)],
    [false, tga(2, 1, [0x01, 10, 20, 30], 10)],
    [false, tga(1, 1, [0x81, 10, 20, 30], 10)],
    [true, new Uint8Array(127)], [true, tpc(1, 1, 4, [1, 2, 3])],
    [true, tpc(4, 4, 2, bc1, true).slice(0, -1)],
    [true, tpc(4, 4, 4, [...bc1, ...bc1], true).slice(0, -1)]
  ];
  for (const [i, [isTPC, b]] of inputs.entries()) {
    assert.throws(() => decodeTexture(b, isTPC), 'Invalid stream #' + i);
  }
});

test('unsupported formats and dimensions are refused even with enough bytes', () => {
  assert.throws(() => decodeTexture(tga(1, 1, [1, 2, 3], 8), false));
  assert.throws(() => decodeTexture(tga(1, 1, [1, 2], 2, 16), false));
  assert.throws(() => decodeTexture(tpc(1, 1, 12, [1, 2, 3, 4]), true));
  assert.throws(() => decodeTexture(tpc(1, 6, 2, new Uint8Array(18)), true));
  assert.throws(() => decodeTexture(tpc(4, 4, 4, bc1, true), true));
  for (const [width, height] of [[0, 1], [1, 0], [4097, 1], [1, 4097]]) {
    const pixels = new Uint8Array(width * height * 3);
    assert.throws(() => decodeTexture(tga(width, height, pixels), false));
    assert.throws(() => decodeTexture(tpc(width, height, 2, pixels), true));
  }
  const limit = encodeMask(4096, 1, new Uint8ClampedArray(4096 * 4));
  assert.equal(decodeTexture(limit, false).width, 4096);
});
