// Extend the original lab without changing its renderer or the 0.7 demo.
function subjects(metal) {
 const base = models, counts = [byId('before').textContent, byId('after').textContent];
 const presets = {
  armor: ['Изогнутая пластина · радиус 220 мм', '#dfb87b', [-.36, .34, 0, .39, .33]],
  weapons: ['Цилиндрический кожух · радиус 30 мм', '#adc6da', [-.62, .28, 0, .213, .138]],
  droids: ['Сферическая панель · радиус 105 мм', '#c4d2d2', [-.37, .25, 0, .245, .186]]
 };
 const available = ['people', ...Object.keys(presets)];
 const choices = { people: base };
 for (const part of metal) {
  const [name, color, view] = presets[part.id];
  choices[part.id] = [false, true].map(after => [prepare({...part, color}, after)]);
  poses[part.id] = view;
 }
 const mm = n => new Intl.NumberFormat('ru', { maximumFractionDigits: 3 }).format(n);
 function select(id) {
  const human = id === 'people';
  for (const other of available) byId(other).setAttribute('aria-pressed', String(id === other));
  models = choices[id];
  byId('counts').hidden = byId('angles').hidden = !human;
  byId('partName').hidden = byId('accuracy').hidden = human;
  if (human) {
   byId('before').textContent = counts[0];
   byId('after').textContent = counts[1];
  } else {
   const part = metal.find(p => p.id === id);
   report([part]);
   byId('partName').textContent = presets[id][0];
   byId('distance').textContent = mm(part.error_before_mm) + ' → ' + mm(part.error_after_mm) + ' мм';
  }
  wire = !human;
  grid.setAttribute('aria-pressed', String(wire));
  choose(human ? 'all' : id);
  byId('reset').onclick = () => select(id);
 }
 for (const id of available) byId(id).onclick = () => select(id);
}
