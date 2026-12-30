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

if (require.main === module) {
  try {
    if (process.argv.length !== 3) throw Error('Передайте папку одного прогона KJK');
    const samples = {};
    for (const name of labels) {
      const file = path.join(process.argv[2], name + '.json');
      const info = fs.lstatSync(file);
      if (!info.isFile() || info.size > 64 * 1024 * 1024) throw Error(name + ': некорректный файл');
      samples[name] = JSON.parse(fs.readFileSync(file, 'utf8'));
    }
    console.log(check(samples));
  } catch (e) {
    console.error(e instanceof SyntaxError || e.code ? 'Не удалось прочитать отчёты KJK' : e.message);
    process.exitCode = 1;
  }
}
module.exports = { check, labels };
