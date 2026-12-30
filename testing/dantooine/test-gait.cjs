'use strict';
const assert = require('node:assert/strict');
const test = require('node:test');
const {check,ticks,cmds} = require('./check-gait.cjs');

const sample = 'done: wait 3000ms (180 frames, 3000 ms)';
function fixture(mutator = () => {}, log = sample) {
  return id => ({log,read(key) {
    const t = key === 'start' ? 375 : Number(key.slice(1));
    const active = !id.endsWith('-off');
    const feet = {moved:[0,0.01],tilts:[2,3],offsets:[0,0.02],drop:id.endsWith('floor') ? 0.02 : 0.01};
    const legs = t === 375 || t === 810 ? 'BOTH_STAND1' :
      t === 550 || t === 625 ? 'BOTH_RUN1' : 'BOTH_WALK1';
    const f = {
      scene:{name:'play pmbbl in danm14aa'}, rtwp:{me:{locomotion:'GroundNav'}},
      sim:{tick:t,hash:String(t).padStart(64,'0')},pipelines:{failed:0},
      characters:{roster:[{who:'player 0',alive:true,legs,feet:active ? feet : null}]},
      loose:{on:active},dangly:{stepped_sum:active ? 9 : 0}
    };
    if (t === 440 && id.endsWith('60-floor')) mutator(f);
    return {facts:f};
  }});
}

test('timeline includes each fixed tick exactly once', () => {
  assert.deepEqual([...cmds.matchAll(/tick (\d+);/g)].map(m=>Number(m[1])),ticks);
  assert.equal((cmds.match(/dump /g) || []).length,13);
});
test('reports measured FPS and renderer differences without publishing hashes', () => {
  const runs = check('classic','m',fixture());
  assert.equal(runs.length,7);
  assert.equal(runs.find(r=>r.id.endsWith('144-on')).fps,60);
  assert.equal(runs[2].deltaVs60mm,10);
  assert.equal(runs[1].deltaVs60mm,null);
  assert.doesNotMatch(JSON.stringify(runs),/[0-9a-f]{64}/);
});
for (const [label,mutate] of Object.entries({
  mismatch:f=>f.sim.hash='b'.repeat(64),
  missing:f=>delete f.sim.hash,
  timing:f=>f.sim.tick++,
  renderer:f=>f.pipelines.failed++,
  body:f=>f.scene.name='play pfbbl in danm14aa',
  mode:f=>f.rtwp.me.locomotion='JaDefault',
  actor:f=>f.characters.roster.push(f.characters.roster[0]),
  animation:f=>f.characters.roster[0].legs='BOTH_STAND1',
  disabled:f=>f.characters.roster[0].feet=null,
  offset:f=>f.characters.roster[0].feet.offsets[0]=0.32,
  tilt:f=>f.characters.roster[0].feet.tilts[1]=NaN,
  stance:f=>f.characters.roster[0].feet.drop=0.26,
  sway:f=>f.dangly.stepped_sum=0,
  cloth:f=>f.loose.on=false,
})) {
  test('rejects '+label,()=>assert.throws(()=>check('classic','m',fixture(mutate)),/tick 440/));
}
test('rejects missing or ambiguous timing',() => {
  for (const log of ['',sample+sample,'done: wait 3000ms (0 frames, 3000 ms)']) {
    assert.throws(()=>check('classic','m',fixture(undefined,log)),/window/);
  }
});
