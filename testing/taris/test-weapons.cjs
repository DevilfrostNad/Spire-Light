'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const { check, labels, checkClassic, classicLabels } = require('./check-weapons.cjs');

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

function classicFixture() {
  return Object.fromEntries(classicLabels.map((label, i) => {
    const blade = label === 'blade', aiming = label === 'aim';
    const target = {entity: 14, tag: 'tar02_shopdroid', alive: true, hostile: true, los: true};
    const item = blade ? 'g_w_vbroshort01' : 'g_w_blstrrfl001';
    const model = blade ? 'w_vbroshort_001' : 'w_blstrrfl_001';
    return [label, {frame: 2*i, elapsed_ms: 20*i, facts: {
      sim: {tick: 3*i, module: 'tar_m02ac'}, pipelines: {failed: 0},
      armory: {holds: {'Seat(0)': [[0, item], null]}},
      rtwp: {
        mode: 'kjk.kotor.classic_rtwp', paused: i < 2,
        cursor_pick: {...target, ui_captured: false}, sticky_target: target,
        me: {entity: 0, locomotion: 'GroundNav', weapon: {drawn: true, shown: i < 2 ? [] : [model]}},
        round: {in_combat: !aiming, queue: aiming ? [] : ['i_attack'],
          queue_count: aiming ? 0 : 1, active_slot: aiming ? null : 'i_attack'},
        anim: {own: {clip: label === 'b7' ? 'b7a1' : 'g7r1'}}
      },
      blaster_view: {bolts_shown: i, flashes_shown: i, live: Number(label === 'b7')}
    }}];
  }));
}

test('classic: mark the candidate frame, even when the paused model is hidden', () => {
  assert.match(checkClassic(classicFixture()), /b7\./);
});
for (const [name, change] of Object.entries({
  mode: s => s.start.facts.rtwp.mode = 'ja',
  cursor: s => s.aim.facts.rtwp.cursor_pick.ui_captured = true,
  lostTarget: s => s.b4.facts.rtwp.sticky_target.entity++,
  paused: s => s.b7.facts.rtwp.paused = true,
  noAttack: s => s.queued.facts.rtwp.round.queue = [],
  hitReaction: s => s.b7.facts.rtwp.anim.own.clip = 'g7g1',
  noBolt: s => s.b7.facts.blaster_view.live = 0,
  reset: s => s.b7.facts.blaster_view.flashes_shown = 0,
  stale: s => s.b3.frame = s.b2.frame,
  twoModels: s => s.blade.facts.rtwp.me.weapon.shown.push('w_blstrrfl_001'),
  wrongHand: s => s.blade.facts.armory = s.b1.facts.armory,
  missing: s => delete s.b8
})) {
  test('classic: reject ' + name, () => {
    const samples = classicFixture();
    change(samples);
    assert.throws(() => checkClassic(samples));
  });
}
