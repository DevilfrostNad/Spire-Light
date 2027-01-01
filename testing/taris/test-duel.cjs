'use strict';
const {test} = require('node:test');
const assert = require('node:assert/strict');
const {compare, compareReplay, compareLive, ticks} = require('./check-duel.cjs');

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

function replays() {
  const cases = [run(false, true), run(true, true), run(true, true)];
  for (const [i, sample] of cases.entries()) {
    for (const [label, {facts}] of Object.entries(sample)) {
      Object.assign(facts.sim, {source:i === 2 ? 'live' : 'replay', cap_hits:0,
        dropped_ms:0, script_faults:[], replay_matched:i < 2 && label === 'final' ? true : null});
      Object.assign(facts.pipelines, {total:2, waiting:0});
    }
  }
  return cases;
}

test('two matching K1 replays and their live reference', () => {
  const samples = replays();
  assert.equal(compareReplay('classic','pfbbl',samples).replayMatched, true);
  assert.throws(() => compareReplay('classic','pfbbl',samples.slice(0,2)));
});

for (const [name, change] of Object.entries({
  'missing acknowledgement': s => delete s[0].final.facts.sim.replay_matched,
  'early divergence': s => s[1].start.facts.sim.replay_matched = false,
  'wrong order': s => s.reverse(),
  'third replay': s => s[2] = s[1],
  'state mismatch': s => s[1].next.facts.sim.hash = 'b'.repeat(64),
  'time loss': s => s[0].start.facts.sim.dropped_ms = 8,
  'still rendering': s => s[1].action.facts.pipelines.waiting = 1,
  'script faults': s => s[2].late.facts.sim.script_faults.push('fault')
})) test('reject replay with ' + name, () => {
  const samples = replays();
  change(samples);
  assert.throws(() => compareReplay('classic','pfbbl',samples));
});

function liveFight() {
  const x = replays()[2];
  for (const v of Object.values(x)) {
    v.facts.rtwp.paused = false;
    v.facts.sim.hash = v.facts.sim.tick.toString(16).padStart(64,'0');
  }
  for (const [label,tick] of Object.entries({aim:3, queued:4, fired:5})) {
    const row = structuredClone(x.start);
    row.frame = tick;
    row.elapsed_ms = tick * 8;
    row.facts.rtwp.paused = true;
    row.facts.rtwp.cursor_pick = {kind:'actor', tag:'tar02_shopdroid', entity:14, ui_captured:false,
      icon:'gui_mp_attacku', flags:['hostile']};
    row.facts.characters.roster[1].id = 14;
    Object.assign(row.facts.sim, {tick, hash:tick.toString(16).padStart(64,'0')});
    x[label] = row;
  }
  return x;
}

test('live combat covers targeting, queue and all five combat ticks', () => {
  const a = liveFight(), b = liveFight();
  for (const row of Object.values(a)) {
    row.facts.loose.on = false;
    row.facts.dangly.stepped_sum = 0;
    row.facts.characters.roster[0].feet = null;
  }
  assert.deepEqual(compareLive('pfbbl',[a,b]).matchedTicks,[3,4,5,125,182,300,625,1250]);
  for (const alter of [
    x => x.queued.facts.sim.hash = 'f'.repeat(64),
    x => x.fired.facts.rtwp.paused = false,
    x => x.start.facts.rtwp.paused = true,
    x => x.start.facts.sim.source = 'replay',
    x => x.aim.frame = x.fired.frame,
    x => x.aim.facts.rtwp.cursor_pick.icon = 'gui_mp_selectu',
    x => x.queued.facts.rtwp.cursor_pick.entity = 8,
    x => x.fired.facts.rtwp.cursor_pick.ui_captured = true,
    x => x.aim.facts.rtwp.cursor_pick.flags = [],
    x => x.aim.facts.pipelines.waiting = 1,
    x => x.next.facts.sim.hash = 'b'.repeat(64)
  ]) {
    const copy = structuredClone(b);
    alter(copy);
    assert.throws(() => compareLive('pfbbl',[a,copy]));
  }
});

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
