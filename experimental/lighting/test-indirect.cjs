'use strict';
// Run with Node.js. The test only reads the standalone HTML file.
const fs=require('node:fs'),assert=require('node:assert/strict');
const html=fs.readFileSync(process.argv[2]||__dirname+'/Spire-Light-Indirect.html','utf8');
assert(!/https?:\/\/|new WebSocket|fetch\(|\bsrc\s*=/.test(html));
const ids={};
for(const [,tag,attrs,id] of html.matchAll(/<(\w+)([^>]*? id="(\w+)"[^>]*)>/g)){
 const el=ids[id]={tag,style:{},attrs:{},classList:{toggle(k,b){el[k]=b}},
 setAttribute(k,v){this.attrs[k]=v},getContext(){
  return {createImageData(w,h){return {width:w,height:h,data:new Uint8ClampedArray(w*h*4)}},putImageData(img){el.img=img}};
 }};
 el.value=attrs.match(/value="(\d+)"/)?.[1];el.checked=attrs.includes('checked');
}
const {f,probe}=new Function('document','requestAnimationFrame',html.split('<script>')[1].split('</script>')[0]+';return {f:indirectAt,probe:sampleAt}')(
 {getElementById:name=>ids[name]},cb=>cb());
const same=()=>Buffer.from(ids.before.img.data).equals(Buffer.from(ids.after.img.data));
assert(!same());
for(const [id,pct] of Object.entries({a0:10,a1:10,a2:10,b0:10,b1:52,b2:94}))assert.equal(ids[id].textContent,pct+' %');
assert.equal(f(1.64,.15,null,true),.15);
assert.equal(f(1.64,null,null,true),0);
assert.equal(f(1.64,.15,.87,false),.15);
const close=(v,w)=>assert(Math.abs(v-w)<1e-8);
for(const [offset,w] of [[-.25,0],[-.24,0],[-.145,.5],[-.05,1],[0,1],[.22,1],[.27,.5],[.32,0]])close(f(1.64+offset,0,1,true),w);
for(const [r,w] of [[0,1],[.145,1],[.2,.5],[.255,0],[.5,0]])close(f(1.64,0,1,true,r),w);
for(let cm=0;cm<220;cm++)close(f(cm/100,.54,.54,true),.54);
for(const cm of [112,130,147,164,184]){
 ids.height.value=cm;ids.height.oninput();
 assert.equal(same(),cm===112||cm===184);
 assert.equal(ids.a0.textContent,ids.b0.textContent);
 assert.equal(ids.a0.textContent,Math.round(probe(1.30,'split',cm/100)*100)+' %');
}
ids.uniform.onclick();assert(same());assert.equal(ids.b2.textContent,'54 %');assert(ids.height.disabled);
ids.missing.onclick();assert(same());assert.equal(ids.b2.textContent,'0 %');assert(ids.faceB.hidden);
ids.marks.checked=false;ids.marks.onchange();assert(ids.pair.clean);
ids.reset.onclick();assert(!same());assert(!ids.pair.clean);assert(!ids.height.disabled);assert(!ids.faceB.hidden);
assert.equal(ids.height.value,147);
console.log('PASS: offline, probes, neck transition, upper cutoff, fallback, 5 heights, uniform, no probes, markers, reset.');
module.exports=ids;
