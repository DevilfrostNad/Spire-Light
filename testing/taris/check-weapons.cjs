// Offline comparison of KJK 0.26.1 snapshots from one local run.
// Never print game data, user paths or a copy of the input documents.
'use strict';
const fs = require('node:fs');
const path = require('node:path');
const labels = ['before', 'swapped', 'fire', 'added', 'returned'];

function count(value) {
  return Number.isSafeInteger(value) && value >= 0;
}

function check(samples) {
  const rows = [];
  let previous;
  for (const label of labels) {
    const row = samples[label];
    const d = row?.facts, me = d?.rtwp?.me;
    if (!count(row?.frame) || !count(row?.elapsed_ms) || !count(d?.sim?.tick) ||
        d.sim.module !== 'tar_m02ac' || d.pipelines?.failed !== 0 ||
        me?.entity !== 0 || me.locomotion !== 'JaDefault')
      throw Error(label + ': проверьте модуль Тариса, персонажа, режим JA и отрисовку');
    if (previous && (row.frame <= previous.frame || row.elapsed_ms <= previous.elapsed_ms ||
        d.sim.tick <= previous.facts.sim.tick))
      throw Error(label + ': нарушена последовательность кадров');
    previous = row;
    if (label === 'before') continue;
    const blade = label === 'returned';
    const held = d.armory?.holds?.['Seat(0)']?.[0]?.[1];
    const expected = blade ? 'g_w_vbroshort01' : 'g_w_blstrrfl001';
    const model = blade ? 'w_vbroshort_001' : 'w_blstrrfl_001';
    if (held !== expected || !Array.isArray(me.weapon?.shown) ||
        !me.weapon.shown.includes(model) || me.weapon.drawn !== true)
      throw Error(label + ': предмет в руке и видимая модель не подтверждены');
    if (!blade) {
      const flashes = d.blaster_view?.flashes_shown;
      const bolts = d.blaster_view?.bolts_shown;
      if (!count(flashes) || !count(bolts) || !count(d.shots?.bolts))
        throw Error(label + ': отсутствуют счётчики выстрелов');
      rows.push({ flashes, bolts, live: d.shots.bolts });
    }
  }
  for (let i = 1; i < rows.length; i++) {
    if (rows[i].flashes < rows[i-1].flashes || rows[i].bolts < rows[i-1].bolts)
      throw Error('Счётчики выстрелов сброшены');
  }
  if (rows[2].flashes <= rows[0].flashes || rows[2].bolts <= rows[0].bolts ||
      !rows.some(r => r.live > 0))
    throw Error('В интервале с винтовкой не подтверждены вспышки и болты');
  return 'Тарис · JA · видны винтовка и затем виброклинок. В интервале с винтовкой есть вспышки и болты. Сверьте источник выстрела по кадрам.';
}

const classicLabels = ['aim', 'queued', 'start', ...Array.from({ length: 15 }, (_, i) => 'b' + (i + 1)), 'blade'];

function checkClassic(samples) {
  const target = samples.aim?.facts?.rtwp?.cursor_pick;
  if (!count(target?.entity) || !target.entity || target.tag !== 'tar02_shopdroid' || target.ui_captured !== false)
    throw Error('aim: курсор должен указывать на тестовую цель в магазине');

  let previous, shots;
  const candidates = [];
  for (const label of classicLabels) {
    const row = samples[label], d = row?.facts, r = d?.rtwp;
    const lock = r?.sticky_target, combat = r?.round, me = r?.me;
    if (!count(row?.frame) || !count(row.elapsed_ms) || !count(d?.sim?.tick) ||
        d.sim.module !== 'tar_m02ac' || d.pipelines?.failed !== 0 ||
        r?.mode !== 'kjk.kotor.classic_rtwp' || me?.entity !== 0 || me.locomotion !== 'GroundNav')
      throw Error(label + ': проверьте модуль, персонажа, классический бой и отрисовку');
    if (previous && (row.frame <= previous.frame || row.elapsed_ms <= previous.elapsed_ms ||
        d.sim.tick <= previous.facts.sim.tick))
      throw Error(label + ': нарушена последовательность кадров');
    previous = row;

    const paused = label === 'aim' || label === 'queued';
    const aimed = label === 'aim', blade = label === 'blade';
    if (lock?.entity !== target.entity || lock.tag !== target.tag || lock.hostile !== true ||
        lock.alive !== true || lock.los !== true || r.paused !== paused ||
        combat?.in_combat !== !aimed || !Array.isArray(combat.queue) ||
        combat.queue_count !== combat.queue.length ||
        (aimed ? combat.queue_count !== 0 : combat.active_slot !== 'i_attack' || combat.queue[0] !== 'i_attack'))
      throw Error(label + ': не подтверждены цель или команда атаки');
    const item = blade ? 'g_w_vbroshort01' : 'g_w_blstrrfl001';
    const model = blade ? 'w_vbroshort_001' : 'w_blstrrfl_001';
    if (d.armory?.holds?.['Seat(0)']?.[0]?.[1] !== item ||
        (!paused && (me.weapon?.drawn !== true || !Array.isArray(me.weapon.shown) ||
          me.weapon.shown.length !== 1 || me.weapon.shown[0] !== model)))
      throw Error(label + ': не подтверждена смена оружия в правой руке');

    const view = d.blaster_view;
    if (!count(view?.flashes_shown) || !count(view.bolts_shown) || !count(view.live) ||
        (shots && (view.flashes_shown < shots.flashes_shown || view.bolts_shown < shots.bolts_shown)))
      throw Error(label + ': нет полных счётчиков или они сброшены');
    shots = view;
    if (paused || blade) continue;
    const baseline = samples.start.facts.blaster_view;
    if (/^b7a[12]$/.test(r.anim?.own?.clip) && view.live > 0 &&
        view.flashes_shown > baseline.flashes_shown && view.bolts_shown > baseline.bolts_shown)
      candidates.push(label);
  }
  if (!candidates.length) throw Error('Во время атаки героя не зафиксирован болт в полёте');
  return 'Тарис · классический бой · винтовка, атака и виброклинок. Сверьте вспышку у ствола игрока на кадрах ' + candidates.join(', ') + '.';
}

if (require.main === module) {
  try {
    const classic = process.argv[2] === '--classic';
    if (process.argv.length !== (classic ? 4 : 3)) throw Error('Передайте папку одного прогона KJK');
    const samples = {};
    for (const name of classic ? classicLabels : labels) {
      const file = path.join(process.argv.at(-1), name + '.json');
      const info = fs.lstatSync(file);
      if (!info.isFile() || info.size > 64 * 1024 * 1024) throw Error(name + ': некорректный файл');
      samples[name] = JSON.parse(fs.readFileSync(file, 'utf8'));
    }
    console.log(classic ? checkClassic(samples) : check(samples));
  } catch (e) {
    console.error(e instanceof SyntaxError || e.code ? 'Не удалось прочитать отчёты KJK' : e.message);
    process.exitCode = 1;
  }
}
module.exports = { check, labels, checkClassic, classicLabels };
