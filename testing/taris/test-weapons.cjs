'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const { check, labels } = require('./check-weapons.cjs');

function fixture() {
  return Object.fromEntries(labels.map((label, i) => {
    const blade = label === 'returned';
    const item = blade ? 'g_w_vbroshort01' : 'g_w_blstrrfl001';
    const model = blade ? 'w_vbroshort_001' : 'w_blstrrfl_001';
    return [label, {frame: 2*i, elapsed_ms: 20*i, facts: {
      rtwp: {me: {entity: 0, locomotion: 'JaDefault', weapon: {drawn: true, shown: [model]}}},
      sim: {tick: 3*i, module: 'tar_m02ac'}, pipelines: {failed: 0},
      armory: {holds: {'Seat(0)': [[0, item], null]}},
      blaster_view: {bolts_shown: i, flashes_shown: i}, shots: {bolts: Number(i === 3)}
    }}];
  }));
}

test('weapon handoff and blaster activity', () => assert.match(check(fixture()), /виброклинок/));
for (const [name, change] of Object.entries({
  actor: s => s.added.facts.rtwp.me.entity++,
  time: s => s.fire.frame = s.swapped.frame,
  mode: s => s.swapped.facts.rtwp.me.locomotion = 'GroundNav',
  missing: s => delete s.swapped,
  pipeline: s => s.fire.facts.pipelines.failed++,
  hidden: s => s.fire.facts.rtwp.me.weapon.shown = [],
  stale: s => s.returned.facts.armory = s.swapped.facts.armory,
  noBolt: s => s.added.facts.shots.bolts = 0,
  noFlash: s => s.fire.facts.blaster_view.flashes_shown = 0,
  incomplete: s => delete s.added.facts.shots
})) {
  test('reject ' + name, () => {
    const samples = fixture();
    change(samples);
    assert.throws(() => check(samples));
  });
}
