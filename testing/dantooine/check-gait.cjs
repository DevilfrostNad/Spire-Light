// Read isolated KJK dump directories. Do not copy game data, paths or hashes
// into the report. Compare identical game ticks, never frame counters.
'use strict';
const fs = require('node:fs');
const path = require('node:path');
const ticks = [375,404,416,428,440,452,464,476,488,550,625,720,810];
const cmds = 'wait world; tick 375; camera 164.4 137.4 2.67 117 -9 63; wait 2s; wait 3s; dump start; screenshot start; ' +
  ticks.slice(1).map(t => 'tick '+t+'; wait 6f; dump t'+t+'; ').join('') + 'screenshot end; quit';
const fail = label => { throw new Error(label); };
function pair(values, max) {
  return Array.isArray(values) && values.length === 2 &&
    values.every(v => Number.isFinite(v) && Math.abs(v) <= max);
}

function check(mode, sex, lookup) {
  const locomotion = {classic:'GroundNav', ja:'JaDefault'}[mode];
  const body = {m:'pmbbl', f:'pfbbl'}[sex];
  if (!locomotion || !body) fail('mode or body');
  const hashes = new Map(), runs = [], drops = new Map();
  for (const limit of [60,30,144]) {
    for (const style of limit === 60 ? ['on','off','floor'] : ['on','off']) {
      const id = ['gait',mode,sex,limit,style].join('-');
      const {log, read} = lookup(id);
      const sample = [...log.matchAll(/done: wait 3000ms \((\d+) frames, (\d+) ms\)/g)];
      if (sample.length !== 1 || +sample[0][1] === 0 || +sample[0][2] < 3000) fail(id+' window');
      const fps = 1000 * Number(sample[0][1]) / Number(sample[0][2]);
      if (!Number.isFinite(fps) || fps <= 0) fail(id+' FPS');
      const active = style !== 'off';
      let maxTilt = 0, maxDrop = 0, maxDelta = 0;
      for (const t of ticks) {
        const at = id+' tick '+t;
        const f = read(t === 375 ? 'start' : 't'+t)?.facts;
        if (f?.scene?.name !== 'play '+body+' in danm14aa' || f?.rtwp?.me?.locomotion !== locomotion ||
            f?.pipelines?.failed !== 0 || f?.sim?.tick !== t || typeof f.sim.hash !== 'string' ||
            !/^[0-9a-f]{64}$/.test(f.sim.hash)) fail(at+' scene, renderer or simulation');
        if (hashes.has(t) && hashes.get(t) !== f.sim.hash) fail(at+' simulation differs');
        hashes.set(t, f.sim.hash);
        const players = f.characters?.roster?.filter(c => c.who === 'player 0');
        const pose = players?.[0];
        const legs = t === 375 || t === 810 ? 'BOTH_STAND1' :
          t === 550 || t === 625 ? 'BOTH_RUN1' :
          t === 720 && mode === 'ja' ? 'BOTH_WALKBACK1' : 'BOTH_WALK1';
        if (players?.length !== 1 || !pose.alive || pose.legs !== legs) fail(at+' gait');
        const feet = pose.feet;
        const sway = f.dangly?.stepped_sum;
        if (f.loose?.on !== active || !Number.isInteger(sway) || sway < 0 ||
            (sway > 0) !== active || (feet != null) !== active) fail(at+' motion switches');
        if (active) {
          if (!Number.isFinite(feet.drop) || feet.drop < 0 || feet.drop > 0.25001 ||
              !pair(feet.tilts,30.001) || !pair(feet.offsets,0.30001) ||
              !pair(feet.moved,Infinity)) fail(at+' feet');
          maxTilt = Math.max(maxTilt, ...feet.tilts.map(Math.abs));
          maxDrop = Math.max(maxDrop, feet.drop * 1000);
          if (!drops.has(t)) drops.set(t, feet.drop);
          maxDelta = Math.max(maxDelta, Math.abs(drops.get(t)-feet.drop)*1000);
        }
      }
      runs.push({id,fps:+fps.toFixed(2), tiltDeg:+maxTilt.toFixed(3),
        dropMm:+maxDrop.toFixed(3), deltaVs60mm:active ? +maxDelta.toFixed(3) : null});
    }
  }
  return runs;
}

module.exports = {check,ticks,cmds};
if (require.main === module) {
  const root = process.argv[2];
  if (root === '--cmds') console.log(cmds);
  else if (!root || process.argv.length !== 3) {
    console.error('Use node check-gait.cjs <root> or --cmds');
    process.exitCode = 2;
  } else {
    function lookup(id) {
      function load(name, json) {
        try {
          const value = fs.readFileSync(path.join(root,id,name),'utf8');
          return json ? JSON.parse(value) : value;
        } catch { fail(id+' missing or invalid '+name); }
      }
      return {log:load('kjk.log'),read:name=>load(name+'.json',true)};
    }
    try {
      const runs = [];
      for (const mode of ['classic','ja']) for (const sex of ['m','f']) runs.push(...check(mode,sex,lookup));
      console.log(JSON.stringify({runs, snapshots:runs.length*ticks.length},null,2));
    } catch (e) {
      console.error(e.message);
      process.exitCode = 1;
    }
  }
}
