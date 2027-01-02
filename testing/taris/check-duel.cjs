// Compare the visible rifle duel at fixed simulation ticks. Keep raw dumps local.
'use strict';
const fs = require('node:fs');
const path = require('node:path');
const ticks = {start:125, action:182, next:300, late:625, final:1250};
const count = n => Number.isSafeInteger(n) && n >= 0;
const ok = (condition, msg) => { if (!condition) throw Error(msg); };

function inspect(samples, mode, body, motion) {
  ok(['classic','ja'].includes(mode) && ['pmbbl','pfbbl'].includes(body) &&
     typeof motion === 'boolean', 'Неизвестный вариант боя');
  let previous, shots = 0, feet = false;
  const states = [];
  for (const [label, tick] of Object.entries(ticks)) {
    const row = samples[label], f = row?.facts, sim = f?.sim, me = f?.rtwp?.me;
    ok(count(row?.frame) && count(row.elapsed_ms) && (!previous ||
       (row.frame > previous.frame && row.elapsed_ms > previous.elapsed_ms)) &&
       sim?.tick === tick && sim.module === 'tar_m02ac' && sim.hz === 125 &&
       typeof sim.hash === 'string' && /^[a-f0-9]{64}$/.test(sim.hash) &&
       f.scene?.name === 'play ' + body + ' in tar_m02ac' && f.pipelines?.failed === 0,
       label + ' — проверьте сцену, такт, время и отрисовку');
    previous = row;
    ok(me?.entity === 0 && (mode === 'ja' ? me.locomotion === 'JaDefault' :
       me.locomotion === 'GroundNav' && f.rtwp.mode === 'kjk.kotor.classic_rtwp'),
       label + ' — другой режим боя');
    const roster = f.characters?.roster;
    ok(Array.isArray(roster), label + ' — нет списка персонажей');
    const players = roster.filter(v => v?.who === 'player 0');
    const targets = roster.filter(v => v?.who === 'tar02_shopdroid');
    const player = players[0], enemy = targets[0];
    ok(players.length === 1 && player.alive === true && Number.isFinite(player.hp) && player.hp > 0 &&
       targets.length === (label === 'final' ? 0 : 1) &&
       (!enemy || (Number.isFinite(enemy.hp) && enemy.alive === (enemy.hp > 0))),
       label + ' — проверьте игрока и тестовую цель');
    ok(f.armory?.holds?.['Seat(0)']?.[0]?.[1] === 'g_w_blstrrfl001' &&
       me.weapon?.drawn === true && [me.weapon.shown, player.weapons].every(models =>
       Array.isArray(models) && models.length === 1 && models[0] === 'w_blstrrfl_001'),
       label + ' — не подтверждена винтовка в руках');
    const bolts = f.blaster_view?.bolts_shown;
    ok(count(bolts) && bolts >= shots, label + ' — неверный счётчик болтов');
    shots = bolts;
    ok(f.loose?.on === motion && count(f.dangly?.stepped_sum) &&
       (motion || (f.dangly.stepped_sum === 0 && player.feet == null)),
       label + ' — проверьте физику и постановку ног');
    feet ||= player.feet != null;
    ok(typeof me.sim_in_combat === 'boolean' &&
       (label !== 'start' || (enemy.alive && me.sim_in_combat)) &&
       (label !== 'late' || (!enemy.alive && !me.sim_in_combat && shots > 0)) &&
       (label !== 'final' || !me.sim_in_combat), label + ' — не подтверждён исход боя');
    states.push({tick, hash:sim.hash, hp:player.hp, target:enemy?.hp ?? null, combat:me.sim_in_combat});
  }
  ok(feet === motion && (!motion || previous.facts.dangly.stepped_sum > 0),
     'Не подтверждены постановка ног и колебания');
  return states;
}

function compare(mode, body, samples) {
  ok(samples.length >= 2, 'Нужны прогоны с физикой и без неё');
  const runs = samples.map((run, i) => inspect(run, mode, body, i !== 0));
  const differingHashes = [];
  for (const [i, first] of runs[0].entries()) {
    ok(runs.every(r => r[i].hp === first.hp && r[i].target === first.target &&
       r[i].combat === first.combat), 'Различается здоровье или состояние боя на такте ' + first.tick);
    if (!runs.every(r => r[i].hash === first.hash)) differingHashes.push(first.tick);
  }
  return {mode, body, runs:runs.length, hp:runs[0].at(-1).hp, differingHashes};
}

const paused = {aim:3, queued:4, fired:5};

// Check the paused targeting and queue before the five combat samples.
// The caller supplies live UI runs, never a playback as a substitute.
function compareLive(body, samples) {
  const times = {...paused, ...ticks};
  for (const run of samples) {
    let last = null;
    for (const [label, tick] of Object.entries(times)) {
      const row = run[label];
      const {sim, rtwp, pipelines} = row.facts;
      ok(count(row.frame) && count(row.elapsed_ms) && (!last ||
         (last.frame < row.frame && last.elapsed_ms < row.elapsed_ms)) &&
         sim.tick === tick && sim.hz === 125 && sim.module === 'tar_m02ac' &&
         sim.source === 'live' && sim.replay_matched == null &&
         rtwp.paused === Object.hasOwn(paused, label) && rtwp.mode === 'kjk.kotor.classic_rtwp' &&
         typeof sim.hash === 'string' && /^[a-f0-9]{64}$/.test(sim.hash) &&
         sim.hash === samples[0][label].facts.sim.hash,
         label + ' — проверьте паузу, источник ввода и состояние игры');
      if (Object.hasOwn(paused, label)) {
        const pick = rtwp.cursor_pick;
        const targets = row.facts.characters?.roster?.filter(c => c.who === 'tar02_shopdroid');
        ok(pick?.kind === 'actor' && pick.tag === 'tar02_shopdroid' &&
           pick.ui_captured === false && pick.icon === 'gui_mp_attacku' &&
           Array.isArray(pick.flags) && pick.flags.includes('hostile') &&
           count(pick.entity) && targets?.length === 1 &&
           targets[0].id === pick.entity && targets[0].alive === true,
           label + ' — курсор не подтверждает атаку дроида');
      }
      ready(label, sim, pipelines);
      last = row;
    }
  }
  return {...compare('classic', body, samples), matchedTicks:Object.values(times)};
}

function ready(label, sim, pipelines) {
  ok(Array.isArray(sim.script_faults) && !sim.script_faults.length &&
     sim.dropped_ms === 0 && sim.cap_hits === 0 && count(pipelines.total) &&
     pipelines.total > 0 && pipelines.waiting === 0 && pipelines.failed === 0,
     label + ' — проверьте скрипты, время и готовность отрисовки');
}

// The last sample is the live reference with motion. The first two
// replay that input with the visual corrections off, then on.
function compareReplay(mode, body, samples) {
  ok(samples.length === 3, 'Нужны два повтора и исходный бой');
  const result = compare(mode, body, samples);
  ok(!result.differingHashes.length, 'Состояния игры в повторах расходятся');
  for (const [i, run] of samples.entries()) {
    for (const label of Object.keys(ticks)) {
      const {sim, pipelines} = run[label].facts;
      const replay = i < 2;
      ok(sim.source === (replay ? 'replay' : 'live') &&
         (replay && label === 'final' ? sim.replay_matched === true :
          sim.replay_matched == null || (replay && sim.replay_matched === true)),
         label + ' — проверьте источник команд и совпадение повтора');
      ready(label, sim, pipelines);
    }
  }
  return {...result, replayMatched:true};
}

// The duel ends before the free-aim sweep. Test both separately so a
// successful hit does not count as correct placement of the rifle.
const sweep = {level:[1475,0], up:[1600,-18], down:[1725,18], again:[1850,0]};
const walk = {level:[1475,0], advance:[1530,0], stride:[1560,0], reverse:[1610,0],
  back:[1640,0], brake:[1695,0], again:[1760,0]};
const runFire = {level:[1475,0], advance:[1518,0], stride:[1535,0], reverse:[1562,0],
  back:[1576,0], brake:[1625,0], again:[1680,0]};
const vector = v => Array.isArray(v) && v.length === 3 && v.every(Number.isFinite);
const mm = n => Math.round(n * 1e5) / 100;

// The forward and backward samples each bracket a step. Use both the
// animation and the measured travel so a foot sliding in place won't pass.
function checkMovement(run, poses, sequence) {
  const origin = run.level.facts.play.soles_m;
  const heading = -158 * Math.PI / 180;
  const along = ([x,y]) => x * Math.cos(heading) + y * Math.sin(heading);
  const delta = label => run[label].facts.play.soles_m.map((v, j) => v - origin[j]);
  const travel = {};
  const gait = sequence === walk ? 'WALK' : 'RUN';
  for (const label of Object.keys(sequence)) {
    const {play, rtwp, armory} = run[label].facts;
    const sign = ['advance','stride'].includes(label) ? 1 : ['reverse','back'].includes(label) ? -1 : 0;
    const clip = sign ? 'BOTH_' + gait + (sign < 0 ? 'BACK1' : '1') : 'BOTH_STAND1';
    ok(play.ground === true && play.legs === clip && vector(play.velocity) &&
       (sign ? sign * along(play.velocity) > 0 : Math.hypot(...play.velocity) < 0.1) &&
       armory?.holds?.['Seat(0)']?.[0]?.[1] === 'g_w_blstrrfl001' &&
       rtwp.me.weapon.shown?.length === 1 && rtwp.me.weapon.shown[0] === 'w_blstrrfl_001',
       label + ' — проверьте шаг, скорость и винтовку');
    travel[label] = along(delta(label));
    poses[label].forwardMm = mm(travel[label]);
  }
  // Backpedalling is slower than running forward. Require a stop after
  // both gaits, but only expect a return to the start in the walking case.
  const atRest = delta('brake');
  ok(travel.advance > 0.1 && travel.stride - travel.advance > 0.2 &&
     travel.reverse - travel.back > 0.2 && travel.back > 0.1 &&
     (sequence === walk ? Math.hypot(...atRest) < 0.05 : travel.back - travel.brake > 0.15) &&
     Math.hypot(...delta('again').map((v,j) => v - atRest[j])) < 0.005,
     'Не подтверждены шаг вперёд, возврат или остановка');
}

function compareSight(body, samples, step = false, fixed = false) {
  return inspectSight(body, samples, sweep, step, fixed);
}

function compareMotion(body, samples, sequence) {
  ok(sequence === walk || sequence === runFire, 'Неизвестный сценарий движения');
  return inspectSight(body, samples, sequence, false, false);
}

// The rest point and the point selected for the current reach are distinct.
// Keep the original motion checks usable for recordings from earlier engines.
function compareGrip(body, samples, sequence) {
  const result = compareMotion(body, samples, sequence);
  for (const [i, run] of samples.entries()) {
    for (const label of Object.keys(sequence)) {
      const sight = run[label].facts.play.sight;
      const {support_gap_m:base, support_actual_gap_m:gap, support_slide_m:slide} = sight;
      // Triangle of palm, original support and actual support. Allow 0.1 mm
      // for coordinates rounded by f32 transforms and the game JSON dump.
      ok(Number.isFinite(gap) && gap >= 0 && Number.isFinite(slide) && slide >= 0 &&
         Math.abs(base - gap) <= slide + 0.0001 && slide <= base + gap + 0.0001,
         label + ' — проверьте расстояния до обеих точек опоры винтовки');
      const pose = result.reports[i].poses[label];
      pose.actualGapMm = mm(gap);
      pose.slideMm = mm(slide);
    }
  }
  return result;
}

function inspectSight(body, samples, sequence, step, fixed) {
  const result = compare('ja', body, samples);
  ok(!result.differingHashes.length, 'Изменилось состояние боя');
  const reports = samples.map((run, i) => {
    const poses = {};
    let previous;
    for (const label of [...Object.keys(ticks), ...Object.keys(sequence)]) {
      const row = run[label], f = row.facts, {sim, play, rtwp} = f;
      ready(label, sim, f.pipelines);
      ok(sim.source === 'live' && sim.step_async === false && sim.replay_matched == null &&
         sim.hz === 125 && sim.module === 'tar_m02ac' && f.scene.name === 'play ' + body + ' in tar_m02ac' &&
         /^[a-f0-9]{64}$/.test(sim.hash) && sim.hash === samples[0][label].facts.sim.hash,
         label + ' — проверьте состояние игры и синхронный шаг');
      const heroes = f.characters.roster.filter(c => c.who === 'player 0');
      const hero = heroes[0];
      ok(heroes.length === 1 && hero.id === 0 && hero.alive === true &&
         rtwp.me.entity === 0 && rtwp.me.locomotion === 'JaDefault' &&
         f.loose.on === (i > 0) && (i > 0 ? hero.feet != null : hero.feet == null),
         label + ' — изменился герой или режим движения');
      if (step && i > 0) {
        const c = hero.feet.contact;
        ok(c?.spire_step === 0 && Array.isArray(c.spire_rise) && c.spire_rise.length === 2 &&
           c.spire_rise.every(z => z === 0), label + ' — на Тарисе сработала поправка для Дантуина');
      }
      if (Object.hasOwn(sequence, label)) {
        const [tick, pitch] = fixed ? [sequence[label][0], 0] : sequence[label];
        const {sight, view, soles_m:soles} = play;
        ok(hero.hp === result.hp && sim.tick === tick && count(row.frame) && row.frame > previous.frame &&
           count(row.elapsed_ms) && row.elapsed_ms > previous.elapsed_ms &&
           rtwp.me.sim_in_combat === false && !f.characters.roster.some(c => c.who === 'tar02_shopdroid') &&
           rtwp.me.weapon?.drawn === true && hero.weapons?.length === 1 &&
           hero.weapons[0] === 'w_blstrrfl_001' && play.torso === 'BOTH_ATTACK3' &&
           count(f.blaster_view.bolts_shown) && f.blaster_view.bolts_shown > previous.facts.blaster_view.bolts_shown,
           label + ' — ожидалась стрельба из винтовки после боя');
        ok(vector(view) && Math.abs(view[0] - pitch) < 0.02 && Math.abs(view[1] + 158) < 0.02 &&
           vector(soles) && vector(run.final.facts.play.soles_m) &&
           (sequence !== sweep && label !== 'level' ||
            Math.hypot(...soles.map((v, j) => v - run.final.facts.play.soles_m[j])) < 0.005) &&
           sight?.raise === (sequence === runFire ? 0 : 1) && vector(sight.muzzle_m) && vector(sight.target_m) &&
           Number.isFinite(sight.support_gap_m) && sight.support_gap_m >= 0 &&
           Number.isFinite(sight.barrel_off_deg) && sight.barrel_off_deg >= 0 && sight.barrel_off_deg <= 180,
           label + ' — неполные данные о позе, хвате или направлении взгляда');
        const distance = Math.hypot(...sight.muzzle_m.map((v, j) => v - sight.target_m[j]));
        ok(Number.isFinite(sight.target_distance_m) && distance > 0.1 &&
           Math.abs(sight.target_distance_m - distance) < 0.001, label + ' — расстояние до цели не совпало');
        poses[label] = {muzzleMm:mm(sight.muzzle_m[2]-soles[2]), targetMm:mm(sight.target_m[2]-soles[2]),
          gapMm:mm(sight.support_gap_m), barrelDeg:Math.round(sight.barrel_off_deg*1000)/1000};
      }
      previous = row;
    }
    const {up, down, level, again} = poses;
    if (sequence !== sweep) {
      checkMovement(run, poses, sequence);
    } else if (fixed) {
      ok(Object.values(poses).every(p => Math.abs(p.targetMm - level.targetMm) < 5),
         'Меняется высота точки прицеливания при постоянном наклоне');
    } else {
      for (const k of ['muzzleMm','targetMm']) {
        ok(up[k] > Math.max(level[k],again[k]) && down[k] < Math.min(level[k],again[k]),
           'Высота ствола или точки прицеливания не следует за наклоном');
      }
    }
    return {poses, returnDeltaMm:Math.abs(Math.round((again.muzzleMm-level.muzzleMm)*100))/100};
  });
  return {...result, reports};
}

function read(directory, live, sequence) {
  const expected = live ? {...paused, ...ticks} : sequence ? {...ticks, ...sequence} : ticks;
  return Object.fromEntries(Object.keys(expected).map(key => {
    const file = path.join(directory, key + '.json');
    const info = fs.lstatSync(file);
    ok(info.isFile() && info.size <= 32 * 1024 * 1024, 'Неверный файл замера');
    return [key, JSON.parse(fs.readFileSync(file, 'utf8'))];
  }));
}

module.exports = {compare, compareReplay, compareLive, compareSight, compareMotion, compareGrip, ticks, sweep, walk, runFire};
if (require.main === module) {
  try {
    const replay = process.argv[2] === '--replay';
    const live = process.argv[2] === '--live';
    const step = process.argv[2] === '--sight-step';
    const fixed = process.argv[2] === '--sight-fixed';
    const grip = ['--grip-walk', '--grip-run'].includes(process.argv[2]);
    const action = grip ? process.argv[2].replace('--grip-', '--') : process.argv[2];
    const moving = action === '--walk' ? walk : action === '--run' ? runFire : null;
    const sight = moving || step || fixed || process.argv[2] === '--sight';
    const [mode, body, ...dirs] = process.argv.slice(replay || live || sight ? 3 : 2);
    ok(!sight || mode === 'ja', 'Проверка прицеливания доступна в Jedi Academy');
    ok(!live || mode === 'classic', 'Проверка паузы доступна в Classic');
    const samples = dirs.map(folder => read(folder, live, moving || (sight && sweep)));
    const result = grip ? compareGrip(body, samples, moving) :
      moving ? compareMotion(body, samples, moving) : sight ? compareSight(body, samples, step, fixed) :
      live ? compareLive(body, samples) : (replay ? compareReplay : compare)(mode, body, samples);
    console.log(JSON.stringify(result));
  } catch (e) {
    console.error(e instanceof SyntaxError || e.code ? 'Проверьте файлы замеров' : e.message);
    process.exitCode = 1;
  }
}
