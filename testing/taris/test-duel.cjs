'use strict';
const {test} = require('node:test');
const assert = require('node:assert/strict');
const {compare, compareReplay, compareLive, compareSight, compareMotion, compareGrip, sweep, walk, runFire, ticks} = require('./check-duel.cjs');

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

function sightRun(motion) {
  const x = run(motion);
  for (const {facts} of Object.values(x)) {
    Object.assign(facts.sim, {source:'live', step_async:false, cap_hits:0, dropped_ms:0, script_faults:[]});
    Object.assign(facts.pipelines, {total:12, waiting:0});
    const hero = facts.characters.roster[0];
    hero.id = 0;
    if (motion) hero.feet.contact = {spire_step:0, spire_rise:[0,0]};
    facts.play = {soles_m:[3,2,0]};
  }
  for (const [label, [tick,pitch]] of Object.entries(sweep)) {
    const row = structuredClone(x.final), {facts} = row;
    row.frame = tick;
    row.elapsed_ms = tick*8;
    facts.sim.tick = tick;
    facts.blaster_view.bolts_shown = tick;
    const z = 1.5 - pitch / 80;
    Object.assign(facts.play, {view:[pitch,-158,0], torso:'BOTH_ATTACK3',
      sight:{raise:1, muzzle_m:[3,2,z], target_m:[1,2,z], target_distance_m:2,
        support_gap_m:0.004, barrel_off_deg:0.34}});
    x[label] = row;
  }
  return x;
}

function walking(motion) {
  const x = sightRun(motion), frame = x.level;
  const positions = {level:0, advance:.28, stride:.72, reverse:.85, back:.42, brake:.02, again:.02};
  for (const [label,[tick]] of Object.entries(walk)) {
    const row = x[label] = structuredClone(frame);
    row.frame = row.facts.sim.tick = row.facts.blaster_view.bolts_shown = tick;
    row.elapsed_ms = tick*8;
    const sign = label === 'advance' || label === 'stride' ? 1 :
      label === 'reverse' || label === 'back' ? -1 : 0;
    Object.assign(row.facts.play, {ground:true, velocity:[-60*sign,-24*sign,0],
      soles_m:[3-positions[label],2,0],
      legs:sign > 0 ? 'BOTH_WALK1' : sign < 0 ? 'BOTH_WALKBACK1' : 'BOTH_STAND1'});
  }
  return x;
}

test('JA rifle grip through an advance, retreat and stop', () => {
  const result = compareMotion('pfbbl', [walking(false), walking(true)], walk);
  for (const {poses} of result.reports) {
    assert.equal(poses.stride.gapMm, 4);
    assert.ok(poses.advance.forwardMm < poses.stride.forwardMm);
    assert.ok(poses.back.forwardMm < poses.reverse.forwardMm);
    assert.equal(poses.brake.forwardMm, poses.again.forwardMm);
  }
  for (const alter of [
    x => x.advance.facts.play.legs = 'BOTH_STAND1',
    x => x.stride.facts.play.velocity = [0,0,0],
    x => x.reverse.facts.play.velocity = [-60,-24,0],
    x => x.reverse.facts.play.soles_m = x.back.facts.play.soles_m,
    x => x.back.facts.play.ground = false,
    x => x.brake.facts.play.soles_m[0] -= .1,
    x => x.again.facts.play.soles_m[0] -= .02,
    x => x.level.facts.armory.holds = {},
    x => x.advance.facts.rtwp.me.weapon.shown = ['other'],
    x => x.stride.facts.play.sight.support_gap_m = -1,
    x => x.again.facts.sim.hash = 'f'.repeat(64)
  ]) {
    const other = walking(true);
    alter(other);
    assert.throws(() => compareMotion('pfbbl', [walking(false), other], walk));
  }
});

test('JA unaimed fire uses the running clips and finishes short of the starting point', () => {
  const cases = [walking(false), walking(true)];
  const offsets = [0, .38, 1.1, 1.47, 1.08, .5, .5];
  for (const x of cases) {
    for (const [i,[label,[tick]]] of Object.entries(runFire).entries()) {
      const row = x[label], {play} = row.facts;
      row.frame = row.facts.sim.tick = tick;
      row.elapsed_ms = tick*8;
      play.legs = play.legs.replace('WALK','RUN');
      play.sight.raise = 0;
      play.soles_m[0] = 3 - offsets[i];
    }
  }
  const check = () => compareMotion('pfbbl', cases, runFire);
  assert.ok(check().reports[0].poses.brake.forwardMm > 400);
  assert.throws(() => compareMotion('pfbbl', cases, walk));
  const stride = cases[1].stride.facts.play;
  stride.sight.raise = 1;
  assert.throws(check);
  stride.sight.raise = 0;
  stride.legs = 'BOTH_WALK1';
  assert.throws(check);
});

test('grip measurement requires both distances for each step, including the control', () => {
  const samples = [walking(false), walking(true)];
  const check = () => compareGrip('pfbbl', samples, walk);
  assert.throws(check);
  for (const run of samples) {
    for (const k of Object.keys(walk)) {
      Object.assign(run[k].facts.play.sight, {support_actual_gap_m:0.004, support_slide_m:0});
    }
  }
  const point = samples[0].stride.facts.play.sight;
  Object.assign(point, {support_gap_m:0.1, support_actual_gap_m:0.006, support_slide_m:0.095});
  const report = check().reports[0].poses.stride;
  assert.equal(report.gapMm, 100);
  assert.equal(report.actualGapMm, 6);
  assert.equal(report.slideMm, 95);
  for (const [gap,slide] of [[null,0.1], [0,undefined], [NaN,0.1], [-1,0.1], [0,-1],
    [0.006,0], [0.006,0.2], [0.4,0.05]]) {
    Object.assign(point, {support_actual_gap_m:gap, support_slide_m:slide});
    assert.throws(check);
  }
});

test('match the duel and free-aim heights after the last hit', () => {
  const a = sightRun(false), b = sightRun(true);
  for (const x of [a,b]) x.start.facts.characters.roster[0].hp += 2;
  const report = compareSight('pfbbl', [a,b], true).reports[1];
  assert.equal(report.poses.up.muzzleMm, 1725);
  assert.equal(report.poses.down.gapMm, 4);
  assert.equal(report.returnDeltaMm, 0);
});

for (const [reason, change] of Object.entries({
  'step correction leaked to combat': f => f.characters.roster[0].feet.contact.spire_step = 1,
  'missing support palm': f => f.play.sight.support_gap_m = null,
  'impossible range': f => f.play.sight.target_distance_m += 2,
  'still in combat': f => f.rtwp.me.sim_in_combat = true,
  'dropped aim': f => f.play.sight.raise = 0,
  'wrong pitch': f => f.play.view[0] = 18,
  'no response to pitch': f => f.play.sight.target_m[2] = f.play.sight.muzzle_m[2] = 1.5,
  'moving player': f => f.play.soles_m[1] += 0.1,
  'different tick hash': f => f.sim.hash = 'f'.repeat(64),
  'wrong weapon': f => f.characters.roster[0].weapons = [],
  'stopped firing': f => f.blaster_view.bolts_shown = 0
})) test('reject free aim with ' + reason, () => {
  const a = sightRun(false), b = sightRun(true);
  change(b.up.facts);
  assert.throws(() => compareSight('pfbbl', [a,b], true));
});

test('control holds pitch and target through all four shots', () => {
  const cases = [sightRun(false), sightRun(true)];
  for (const x of cases) {
    for (const label of ['up','down']) {
      const play = x[label].facts.play;
      play.view[0] = 0;
      play.sight.target_m[2] = play.sight.muzzle_m[2] = 1.5;
    }
  }
  assert.equal(compareSight('pfbbl', cases, false, true).reports[0].returnDeltaMm, 0);
  assert.throws(() => compareSight('pfbbl', cases));
  cases[1].up.facts.play.sight.target_m[2] = cases[1].up.facts.play.sight.muzzle_m[2] = 1.53;
  assert.throws(() => compareSight('pfbbl', cases, false, true));
});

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
