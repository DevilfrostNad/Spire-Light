'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const { compare, degrees } = require('./check-pivot.cjs');

function fixture(detail) {
  const log = 'done: wait 4000ms (240 frames, 4000 ms)\n' +
    (detail ? 'Spire Light detail c_drdprot kind=Droid added=347\n' : '');
  const frames = Array.from({length: 12}, (_, i) => ({
    frame: 100 + 12*i, facts: {
      sim: {tick: 5098 + 2*i, hash: i.toString(16).repeat(64), module: 'tar_m02ac'},
      rtwp: {mode: 'kjk.kotor.classic_rtwp'}, pipelines: {failed: 0},
      characters: {roster: [{id: 9, who: 'tar02_droidprot', soles_m: [2,3,0],
        legs_yaw: 183 + 16*i, legs: i < 2 ? 'BOTH_STAND1' : 'BOTH_WALK1'}]}
    }
  }));
  return {log, frames};
}
const actor = sample => sample.frames[5].facts.characters.roster[0];

test('wrapped yaw in either direction', () => {
  assert.equal(degrees(359, 1), 2);
  assert.equal(degrees(0, -361), 1);
});
test('measure render differences independently of simulation', () => {
  const right = fixture(true);
  actor(right).legs_yaw += 3;
  actor(right).soles_m[1] += 0.01;
  assert.deepEqual(compare(fixture(false), right), {
    mode: 'pair', pairs: 12, fps: [60,60], turnDegrees: [176,176], maxDeltaDegrees: 3,
    tick: 5108, shifted: 1, maxPositionDeltaCm: 1
  });
});
for (const [label, change] of Object.entries({
  'missing sample': x => x.frames.pop(),
  'other module': x => x.frames[0].facts.sim.module = 'end_m01aa',
  'wrong actor': x => actor(x).id = 8,
  'duplicate actor': x => x.frames[5].facts.characters.roster.push(actor(x)),
  'pipeline failure': x => x.frames[4].facts.pipelines.failed = 1,
  'wrong mode': x => x.frames[0].facts.rtwp.mode = null,
  'wrong tick': x => x.frames[5].facts.sim.tick++,
  'non-monotone frames': x => x.frames[6].frame = x.frames[5].frame,
  'different simulation': x => x.frames[7].facts.sim.hash = 'f'.repeat(64),
  'wrong pose': x => actor(x).legs = 'BOTH_STAND1',
  'did not turn': x => x.frames[11].facts.characters.roster[0].legs_yaw = 180,
  'missing yaw': x => delete actor(x).legs_yaw,
  'bad coordinate': x => actor(x).soles_m[1] = null,
  'no detail evidence': x => x.log = fixture(false).log,
  'unexpected topology': x => x.log = x.log.replace('347','127'),
  'ambiguous measurement': x => x.log += x.log,
  'no timing data': x => x.log = x.log.split('\n')[1]
})) {
  test('reject ' + label, () => {
    const right = fixture(true);
    change(right);
    assert.throws(() => compare(fixture(false), right));
  });
}
test('require an explicit control mode for identical detail settings', () => {
  for (const [mode, enabled] of [['repeat-base',false],['repeat-detail',true]]) {
    assert.equal(compare(fixture(enabled), fixture(enabled), mode).maxDeltaDegrees, 0);
    assert.throws(() => compare(fixture(false), fixture(true), mode));
  }
  assert.throws(() => compare(fixture(false), fixture(true), 'unknown'));
});
test('reject a comparison of the modified mesh against itself', () => {
  assert.throws(() => compare(fixture(true), fixture(true)));
});
