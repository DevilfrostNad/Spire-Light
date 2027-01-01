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

function read(directory, live) {
  return Object.fromEntries(Object.keys(live ? {...paused, ...ticks} : ticks).map(key => {
    const file = path.join(directory, key + '.json');
    const info = fs.lstatSync(file);
    ok(info.isFile() && info.size <= 32 * 1024 * 1024, 'Неверный файл замера');
    return [key, JSON.parse(fs.readFileSync(file, 'utf8'))];
  }));
}

module.exports = {compare, compareReplay, compareLive, ticks};
if (require.main === module) {
  try {
    const replay = process.argv[2] === '--replay';
    const live = process.argv[2] === '--live';
    const [mode, body, ...dirs] = process.argv.slice(replay || live ? 3 : 2);
    ok(!live || mode === 'classic', 'Проверка паузы доступна в Classic');
    const samples = dirs.map(folder => read(folder, live));
    const result = live ? compareLive(body, samples) : (replay ? compareReplay : compare)(mode, body, samples);
    console.log(JSON.stringify(result));
  } catch (e) {
    console.error(e instanceof SyntaxError || e.code ? 'Проверьте файлы замеров' : e.message);
    process.exitCode = 1;
  }
}
