'use strict';
// Run the embedded offline model and its UI with Node.js >= 18, no dependencies.
const fs=require('node:fs'),assert=require('node:assert/strict');
const html=fs.readFileSync(process.argv[2]||__dirname+'/Spire-Light-Volumetrics.html','utf8');
assert(!/https?:\/\/|new WebSocket|fetch\(|\bsrc\s*=/.test(html));
const ids={};
for(const [,tag,attrs,id] of html.matchAll(/<(\w+)([^>]*? id="(\w+)"[^>]*)>/g)){
 ids[id]={tag,attrs:{},setAttribute(key,v){this.attrs[key]=v},
  querySelector(){return this.pin?{remove:()=>{this.pin=null}}:null},
  insertAdjacentHTML(where,svg){assert.equal(where,'beforeend');this.pin=svg},
  value:attrs.match(/value="(\d+)"/)?.[1]};
}
let next=null;
const impl=new Function('document','requestAnimationFrame','cancelAnimationFrame',
 html.split('<script>')[1].split('</script>')[0]+';return {model,evaluate,select,lights,makeLight,strip,scene}')(
 {getElementById:name=>ids[name]},cb=>{next=cb;return 1},()=>{next=null});
const {model,evaluate,select,lights,makeLight}=impl;
const approx=(a,b)=>assert(Math.abs(a-b)<1e-10);
const sphere=(x,z,r=1)=>evaluate(makeLight('S',x,z,r,1),0);
const initial=model(0,10);
assert.equal(lights.length,59);
assert.equal(new Set(lights.map(v=>v.id)).size,lights.length);
const a=evaluate(lights[0],0),b=evaluate(lights[1],0);
assert(a.visible&&a.candidate);
assert(!b.visible&&b.candidate);
assert.equal(a.score.toFixed(3),'0.207');
assert.equal(b.score.toFixed(3),'0.270');
assert.equal(initial.left.count,5);
assert.equal(initial.right.count,10);
assert(!initial.left.slots.some(v=>v.id==='A'));
assert(initial.left.slots.some(v=>v.id==='B'));
assert(initial.right.slots.some(v=>v.id==='A'));
assert(!initial.right.slots.some(v=>v.id==='B'));
assert(!sphere(0,-.5).visible);
assert(!sphere(0,37).visible);
approx(sphere(0,36.9).edge,.5);
assert(!sphere(0,44.01).candidate);
assert(!sphere(0,6,.2).candidate);
assert(!evaluate(makeLight('S',0,4,.9,.03),0).candidate);
for(const side of [-1,1]){
 const nearEdge=sphere(side*(3+.9*Math.SQRT2),3);
 assert(nearEdge.visible);
 approx(nearEdge.edge,.5);
 assert.equal(sphere(side*(3+1.01*Math.SQRT2),3).visible,false);
 approx(sphere(side*(3+.75*Math.SQRT2),3).edge,1);
 const sy=Math.hypot(1,9/16);
 const vertical=k=>evaluate({...makeLight('V',0,3),y:side*(3*9/16+k*sy)},0);
 approx(vertical(.9).edge,.5);
 assert(!vertical(1.02).visible);
}
const tied=select([{...a,score:1.125},{...a,score:1},{...a,score:1}],2,true);
assert.equal(tied.count,2);approx(tied.slots[0].fade,.5);approx(tied.slots[1].fade,0);
const few=select([a,b],10,true);
assert.equal(few.count,1);assert.equal(few.cutoff,0);assert.equal(few.slots[0].fade,1);
for(const budget of [10,16]){
 let low=Infinity,high=-Infinity;
 for(let angle=0;angle<=180;angle++){
  const {left,right}=model(angle,budget);
  assert.equal(right.wasted,0);
  assert(right.count<=budget&&left.count<=budget);
  assert(right.count>=left.count);
  low=Math.min(low,left.count);high=Math.max(high,left.count);
  for(const s of [left,right]){
   assert.equal(s.count+s.wasted,s.slots.length);
   for(const [i,v] of s.slots.entries()){
    if(i>0)assert(v.priority<=s.slots[i-1].priority);
    assert(v.fade>=0&&v.fade<=1);
    approx(v.priority,s===left?v.score:v.score*v.edge);
    approx(v.fade,s.cutoff?Math.min(1,Math.max(0,4*(v.priority/s.cutoff-1))):1);
   }
  }
 }
 console.log('180° sweep, limit '+budget+': visible in KJK '+low+'…'+high);
}
const before=ids.before.innerHTML,after=ids.after.innerHTML;
assert(ids.before.pin&&ids.after.pin===ids.before.pin);
assert.notEqual(before,after);
assert(!/NaN|undefined/.test(before+after));
assert.equal(ids.aCount.textContent,'5 / 10');
assert.equal(ids.bCount.textContent,'10 / 10');
ids.high.onclick();assert.equal(ids.bCount.textContent,'16 / 16');
ids.angle.value=90;ids.angle.oninput();assert.notEqual(ids.after.innerHTML,after);
ids.play.onclick();next(0);next(100);assert(+ids.angle.value>90);
ids.play.onclick();assert.equal(next,null);
ids.before.onclick({target:{closest(){return {getAttribute(){return 'B'}}}}});
assert.equal(ids.focus.value,'B');
ids.angle.value=179;ids.angle.oninput();ids.play.onclick();next(1000);next(1100);
assert.equal(+ids.angle.value,180);assert.equal(next,null);
ids.reset.onclick();assert.equal(ids.focus.value,'A');
assert.equal(ids.before.innerHTML,before);assert.equal(ids.after.innerHTML,after);
console.log('PASS: offline model, sphere intersection, edge score, cutoff, 362 camera poses, controls and SVG.');
module.exports=Object.assign(ids,impl);
