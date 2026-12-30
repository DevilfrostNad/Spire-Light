'use strict';
// Node.js test of the actual offline viewer with an in-memory Canvas surface.
const fs=require('node:fs'),assert=require('node:assert/strict');
const html=fs.readFileSync(process.argv[2]||__dirname+'/Spire-Light-Water.html','utf8');
assert(!/https?:\/\/|new WebSocket|fetch\(|\bsrc\s*=/.test(html));
const ids={};
for(const [,tag,attrs,id] of html.matchAll(/<(\w+)([^>]*? id="(\w+)"[^>]*)>/g)){
 const el=ids[id]={tag,style:{},attrs:{},classList:{toggle(k,b){el[k]=b}},
 setAttribute(k,v){this.attrs[k]=v},getBoundingClientRect(){return {width:540,height:324,left:0,top:0}},
 setPointerCapture(id){this.id=id},hasPointerCapture(id){return this.id===id},
 getContext(){return {createImageData(w,h){return {width:w,height:h,data:new Uint8ClampedArray(w*h*4)}},putImageData(img){el.img=img}}}};
 el.value=attrs.match(/value="(\d+)"/)?.[1];el.checked=attrs.includes('checked');
}
let pending=null;
const {baseline,shared,difference,normFactor}=new Function('document','requestAnimationFrame','cancelAnimationFrame','matchMedia',
 html.split('<script>')[1].split('</script>')[0]+';return {baseline,shared,difference,normFactor}')(
 {getElementById:name=>ids[name]},cb=>{pending=cb;return 1},()=>{pending=null},()=>({matches:false}));
const img=id=>Buffer.from(ids[id].img.data);
const before=img('before'),after=img('after');
assert.equal(before.length,540*324*4);assert(!before.equals(after));
assert(before.subarray(0,540*119*4).equals(after.subarray(0,540*119*4)));
assert.equal(0,difference(0,0,0,0));
assert.equal(0,baseline(0,0));
assert(Math.abs(baseline(.3,-.56)-.62*(.24*.3-.26*.56))<1e-10);
assert.equal(Number(ids.filter.value),25);
const nearly=(a,b)=>assert(Math.abs(a-b)<1e-10);
nearly(shared(.1,.4,-.17,.83,1.38,.7,.25),.1*.24*(.65+.5*.83)+.4*.26*1.38-.17*.19*1.38*.7*.25);
nearly(shared(.1,.4,-.17,.83,1.38,.7,0),.1*.24*(.65+.5*.83)+.4*.26*1.38);
nearly(shared(.1,.4,-.17,.83,1.38,0,1),.1*.24*(.65+.5*.83)+.4*.26*1.38);
nearly(normFactor(.4,.1),(.96/Math.sqrt(1.17))/(.04+.96/Math.sqrt(1.17)));
assert(pending);pending(0);pending(48);assert(!before.equals(img('before')));
ids.play.onclick();assert.equal(pending,null);
ids.step.onclick();assert.equal(pending,null);
ids.reset.onclick();assert(before.equals(img('before')));assert(after.equals(img('after')));
ids.filter.value=0;ids.filter.oninput();
assert(before.equals(img('before')));assert(!after.equals(img('after')));
ids.filter.value=100;ids.filter.oninput();assert(before.equals(img('before')));assert.equal(ids.angleB.textContent,'0,00°');
for(const value of [0,90,180,270,359]){
 ids.wind.value=value;ids.wind.oninput();
 assert(!before.equals(img('before')));assert(!after.equals(img('after')));
 assert(!ids.angleA.textContent.includes('NaN'));assert.equal(ids.angleB.textContent,'0,00°');
}
ids.marks.checked=false;ids.marks.onchange();assert(ids.pair.clean);
ids.before.onpointerdown({isPrimary:true,pointerId:6,clientX:240,clientY:176});assert(!ids.pair.clean);
assert.equal(ids.mA.style.left,ids.mB.style.left);assert.equal(ids.mA.style.top,ids.mB.style.top);
ids.reset.onclick();assert(before.equals(img('before')));assert(after.equals(img('after')));
assert.equal(Number(ids.filter.value),25);
console.log('PASS: offline, both views, same sky, wave motion, normals, filtering, 5 wind angles, controls, pause and reset.');
module.exports=ids;
