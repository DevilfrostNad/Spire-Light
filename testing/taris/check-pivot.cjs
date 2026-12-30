// Compare KJK 0.26.1 snapshots locally. Only aggregate values leave the reader.
'use strict';
const fs = require('node:fs');
const path = require('node:path');

function degrees(a, b) {
  const d = Math.abs(a - b) % 360;
  return Math.min(d, 360 - d);
}

function collect({log, frames}, detailed) {
  const detail = [...log.matchAll(/Spire Light detail c_drdprot kind=Droid added=(\d+)\b/g)];
  if (detailed ? !detail.length || detail.some(m => Number(m[1]) !== 347) : detail.length)
    throw Error('Проверьте порядок каталогов и загрузку модели дроида');
  const waits = [...log.matchAll(/done: wait 4000ms \((\d+) frames, (\d+) ms\)/g)];
  if (waits.length !== 1 || Number(waits[0][1]) < 1 || Number(waits[0][2]) < 4000)
    throw Error('Нужен один четырёхсекундный замер перед поворотом');
  const fps = Number(waits[0][1]) * 1000 / Number(waits[0][2]);
  let last = -1;
  const samples = [];
  for (let i = 0; i < 12; i++) {
    const row = frames[i], d = row?.facts, sim = d?.sim;
    if (!Number.isSafeInteger(row?.frame) || row.frame <= last ||
        sim?.module !== 'tar_m02ac' || sim.tick !== 5098 + i * 2 ||
        typeof sim.hash !== 'string' || !/^[a-f0-9]{64}$/.test(sim.hash) ||
        d.pipelines?.failed !== 0 || d.rtwp?.mode !== 'kjk.kotor.classic_rtwp')
      throw Error('Проверьте порядок, модуль, режим и отрисовку кадра p' + i);
    last = row.frame;
    const actors = d.characters?.roster;
    const matches = Array.isArray(actors) ? actors.filter(a => a?.id === 9) : [];
    const a = matches[0];
    if (matches.length !== 1 || a.who !== 'tar02_droidprot' ||
        !Array.isArray(a.soles_m) || a.soles_m.length !== 3 ||
        !a.soles_m.every(Number.isFinite) || !Number.isFinite(a.legs_yaw) ||
        !['BOTH_STAND1', 'BOTH_WALK1'].includes(a.legs))
      throw Error('Нет однозначной позы протокольного дроида в p' + i);
    samples.push({a, hash: sim.hash});
  }
  const first = samples[0].a, end = samples[11].a;
  const turn = degrees(first.legs_yaw, end.legs_yaw);
  if (first.legs !== 'BOTH_STAND1' || end.legs !== 'BOTH_WALK1' || turn < 150)
    throw Error('Нет перехода от остановки к развороту и шагу');
  return {fps, samples, turn};
}

function compare(off, on, mode = 'pair') {
  if (!['pair','repeat-base','repeat-detail'].includes(mode))
    throw Error('Выберите pair, repeat-base или repeat-detail');
  const left = collect(off, mode === 'repeat-detail');
  const right = collect(on, mode !== 'repeat-base');
  // soles_m is a render sample, not the deterministic simulation state.
  // Report its discrepancy even for matching simulation hashes.
  let largest = -1, at, maxDistance = 0, shifted = 0;
  left.samples.forEach(({a, hash}, i) => {
    const {a: b, hash: other} = right.samples[i];
    if (hash !== other || a.legs !== b.legs)
      throw Error('Состояние симуляции или фаза движения разошлись в p' + i);
    const distance = Math.hypot(...a.soles_m.map((v, j) => v - b.soles_m[j]));
    maxDistance = Math.max(maxDistance, distance);
    if (distance > 0) shifted++;
    const diff = degrees(a.legs_yaw, b.legs_yaw);
    if (diff > largest) { largest = diff; at = 5098 + 2*i; }
  });
  const fmt = n => Number(n.toFixed(2));
  return {mode, pairs: 12, fps: [fmt(left.fps), fmt(right.fps)],
    turnDegrees: [fmt(left.turn), fmt(right.turn)], maxDeltaDegrees: fmt(largest), tick: at,
    shifted, maxPositionDeltaCm: fmt(maxDistance * 100)};
}

function read(dir) {
  return {log: fs.readFileSync(path.join(dir, 'kjk.log'), 'utf8'),
    frames: Array.from({length: 12}, (_, i) =>
      JSON.parse(fs.readFileSync(path.join(dir, 'p' + i + '.json'), 'utf8')))};
}
if (require.main === module) {
  let inputs;
  try {
    if (![4,5].includes(process.argv.length) ||
        (process.argv.length === 5 && !['pair','repeat-base','repeat-detail'].includes(process.argv[4]))) throw Error();
    const [a,b] = process.argv.slice(2,4);
    if (fs.realpathSync(a) === fs.realpathSync(b)) throw Error();
    inputs = [read(a),read(b),process.argv[4]];
  } catch {
    console.error('Укажите два разных каталога KJK с kjk.log и p0…p11.json');
    process.exitCode = 2;
  }
  if (inputs) {
    try { console.log(JSON.stringify(compare(...inputs))); }
    catch (e) { console.error(e.message); process.exitCode = 1; }
  }
}
module.exports = {compare, degrees};
