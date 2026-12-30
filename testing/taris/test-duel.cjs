'use strict';
const {test} = require('node:test');
const assert = require('node:assert/strict');
const {compare, ticks} = require('./check-duel.cjs');

function run(motion, classic = false) {
  return Object.fromEntries(Object.entries(ticks).map(([label,tick]) => {
    const alive = tick < 625, shown = ['w_blstrrfl_001'];
    const roster = [{who:'player 0', alive:true, hp:12, weapons:shown, feet:motion ? {} : null}];
    if (label !== 'final') roster.push({who:'tar02_shopdroid', alive, hp:alive ? 8 : 0});
    return [label, {frame:tick, elapsed_ms:tick*8, facts:{
      characters:{roster}, scene:{name:'play pfbbl in tar_m02ac'}, pipelines:{failed:0},
      sim:{tick, hz:125, module:'tar_m02ac', hash:'a'.repeat(64)},
      rtwp:{mode:classic ? 'kjk.kotor.classic_rtwp' : null,
        me:{entity:0, locomotion:classic ? 'GroundNav' : 'JaDefault',
          sim_in_combat:alive, weapon:{drawn:true,shown}}},
      armory:{holds:{'Seat(0)':[[0,'g_w_blstrrfl001']]}}, blaster_view:{bolts_shown:alive ? 0 : 7},
      loose:{on:motion}, dangly:{stepped_sum:motion ? 1 : 0}
    }}];
  }));
}

test('JA with and without motion', () => {
  assert.deepEqual(compare('ja','pfbbl',[run(false),run(true)]),
    {mode:'ja',body:'pfbbl',runs:2,hp:12,differingHashes:[]});
});
test('classic reports hash divergence even in a control repeat', () => {
  const repeat = run(true,true);
  repeat.next.facts.sim.hash = 'f'.repeat(64);
  assert.deepEqual(compare('classic','pfbbl',[run(false,true),run(true,true),repeat]).differingHashes,[300]);
});
for (const [reason,alter] of Object.entries({
  'missing sample': x => delete x.action,
  'clock': x => x.next.elapsed_ms = x.start.elapsed_ms,
  'wrong tick': x => x.late.facts.sim.tick++,
  'wrong body': x => x.start.facts.scene.name = 'play pmbbl in tar_m02ac',
  'wrong combat': x => x.start.facts.rtwp.me.locomotion = 'GroundNav',
  'wrong module': x => x.start.facts.sim.module = 'tar_m02ae',
  'pipeline': x => x.final.facts.pipelines.failed++,
  'missing feet': x => Object.values(x).forEach(v => delete v.facts.characters.roster[0].feet),
  'wrong motion': x => x.start.facts.loose.on = false,
  'no sway': x => x.final.facts.dangly.stepped_sum = 0,
  'wrong model': x => x.action.facts.rtwp.me.weapon.shown = ['other'],
  'missing rifle': x => delete x.action.facts.armory,
  'no shots': x => x.late.facts.blaster_view.bolts_shown = 0,
  'target disappeared early': x => x.late.facts.characters.roster.pop(),
  'two targets': x => x.late.facts.characters.roster.push(x.late.facts.characters.roster[1]),
  'player hurt': x => x.next.facts.characters.roster[0].hp--,
  'different target HP': x => x.next.facts.characters.roster[1].hp--,
  'fight still active': x => x.late.facts.rtwp.me.sim_in_combat = true,
  'bad hash': x => x.final.facts.sim.hash = ''
})) test('reject ' + reason, () => {
  const modified = run(true);
  alter(modified);
  assert.throws(() => compare('ja','pfbbl',[run(false),modified]));
});
