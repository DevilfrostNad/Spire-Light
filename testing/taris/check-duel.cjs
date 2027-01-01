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
      ok(Array.isArray(sim.script_faults) && !sim.script_faults.length &&
         sim.dropped_ms === 0 && sim.cap_hits === 0 && count(pipelines.total) &&
         pipelines.total > 0 && pipelines.waiting === 0,
         label + ' — проверьте скрипты, время и готовность отрисовки');
    }
  }
  return {...result, replayMatched:true};
}

function read(directory) {
  return Object.fromEntries(Object.keys(ticks).map(key => {
    const file = path.join(directory, key + '.json');
    const info = fs.lstatSync(file);
    ok(info.isFile() && info.size <= 32 * 1024 * 1024, 'Неверный файл замера');
    return [key, JSON.parse(fs.readFileSync(file, 'utf8'))];
  }));
}

module.exports = {compare, compareReplay, ticks};
if (require.main === module) {
  try {
    const replay = process.argv[2] === '--replay';
    const [mode, body, ...dirs] = process.argv.slice(replay ? 3 : 2);
    console.log(JSON.stringify((replay ? compareReplay : compare)(mode, body, dirs.map(read))));
  } catch (e) {
    console.error(e instanceof SyntaxError || e.code ? 'Проверьте файлы замеров' : e.message);
    process.exitCode = 1;
  }
}
