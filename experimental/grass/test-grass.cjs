'use strict';
// In-memory test of the embedded code. Only Node's built-in modules are used.
const fs=require('node:fs'),assert=require('node:assert/strict');
const html=fs.readFileSync(process.argv[2]||__dirname+'/Spire-Light-Grass.html','utf8');
assert(!/https?:\/\/|new WebSocket|fetch\(|\bsrc\s*=/.test(html));
const ids={};
function element(tag){
 const el={tag,style:{},attrs:{},dataset:{},children:[],
 append(child){this.children.push(child)},classList:{toggle(k,b){el[k]=b}},
 setAttribute(k,v){this.attrs[k]=v},getBoundingClientRect(){return {width:660,height:400,left:0,top:0}},
 setPointerCapture(id){this.id=id},hasPointerCapture(id){return this.id===id},
 getContext(){return {createImageData(w,h){return {width:w,height:h,data:new Uint8ClampedArray(w*h*4)}},putImageData(img){el.img=img}}}};
 return el;
}
for(const [,tag,attrs,id] of html.matchAll(/<(\w+)([^>]*? id="(\w+)"[^>]*)>/g)){
 const el=ids[id]=element(tag);el.value=attrs.match(/value="(\d+)"/)?.[1];el.checked=attrs.includes('checked');
}
const {profiles,fadeAt,meanFade,inRange,fogChannel,toY,toDistance}=new Function('document','requestAnimationFrame',
 html.split('<script>')[1].split('</script>')[0]+';return {profiles,fadeAt,meanFade,inRange,fogChannel,toY,toDistance}')(
 {getElementById:name=>ids[name],createElement:element},cb=>cb());
const same=()=>Buffer.from(ids.before.img.data).equals(Buffer.from(ids.after.img.data));
const close=(v,w)=>assert(Math.abs(v-w)<1e-8);
const {off,lite,full}=profiles;
assert.deepEqual(off.far,[30,30,30,30]);assert.deepEqual(lite.far,[45,30,30,30]);assert.deepEqual(full.far,[60,45,30,30]);
assert(!same());
for(const d of [0,5,15,22,30,34,45,47,51,60,65])close(toDistance(toY(d)/400),d);
for(const far of [30,45,60]){
 close(fadeAt(0,far),1);close(fadeAt(15,far),1);close(fadeAt(far,far),0);close(fadeAt(far+2,far),0);
 close(fadeAt(Math.sqrt((225+far**2)/2),far),.5);
}
for(const p of [off,lite,full]){
 let last=1;
 for(let d=0;d<=65;d+=.25){
  const u=meanFade(d,p);assert(u>=0&&u<=last);last=u;
  assert(u<=inRange(d,p));
  assert(meanFade(d,off)<=meanFade(d,lite)&&meanFade(d,lite)<=meanFade(d,full));
 }
 close(fogChannel(.2,.8,0,p),.2**2.2);close(fogChannel(.2,.8,1,p),.8**2.2);
}
assert.equal(ids.colorA.textContent,'0,321');assert.equal(ids.colorB.textContent,'0,218');
close(meanFade(30,off),0);close(meanFade(30,lite),.625/4);close(meanFade(30,full),(.625+.8)/4);
close(inRange(30,full),.5);close(inRange(45,full),.25);close(inRange(45,lite),0);
const before=Buffer.from(ids.before.img.data),after=Buffer.from(ids.after.img.data);
ids.off.onclick();assert(same());assert.equal(ids.colorA.textContent,ids.colorB.textContent);
ids.lite.onclick();assert(!same());assert.equal(ids.bCount.textContent,'25 %');
ids.distance.value=45;ids.distance.oninput();assert.equal(ids.bCount.textContent,'0 %');
ids.full.onclick();assert.equal(ids.bCount.textContent,'25 %');
ids.before.onpointerdown({isPrimary:true,pointerId:6,clientX:240,clientY:toY(33)});assert.equal(+ids.distance.value,33);
ids.after.onpointerdown({isPrimary:true,pointerId:8,clientX:240,clientY:toY(60)});assert.equal(+ids.distance.value,60);
ids.chart.onpointerdown({isPrimary:true,pointerId:2,clientX:660*225/456,clientY:50});assert.equal(+ids.distance.value,30);
ids.marks.checked=false;ids.marks.onchange();assert(ids.pair.clean);
for(const n of [0,100]){ids.fog.value=n;ids.fog.oninput();assert.equal(ids.colorA.textContent,ids.colorB.textContent)}
for(const [d,expect] of [[0,'0,00'],[32,'0,00'],[45,'0,81'],[60,'1,70'],[100,'3,81'],[200,'7,83']]){
 ids.depth.value=d;ids.depth.oninput();assert.equal(ids.weight.textContent,expect+' %');
}
ids.reset.onclick();assert.equal(ids.depth.value,100);assert.equal(ids.weight.textContent,'3,81 %');
assert(!same());assert(!ids.pair.clean);assert.equal(+ids.fog.value,50);
assert(before.equals(Buffer.from(ids.before.img.data)));assert(after.equals(Buffer.from(ids.after.img.data)));
console.log('PASS: offline, four stable groups, three profiles, alpha curves, fog mixing, pointer, chart, overlay, horizon haze and reset.');
module.exports=ids;
