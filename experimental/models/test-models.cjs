'use strict';
// Node.js 18+, no third-party modules, display server or network needed.
// Only execute trusted copies of this project's HTML, which contains JS.
const fs=require('node:fs'),assert=require('node:assert/strict'),zlib=require('node:zlib');
const html=fs.readFileSync(process.argv[2]||__dirname+'/Spire-Light-Models.html','utf8');
assert(!/https?:\/\/|new WebSocket|fetch\(|\bsrc\s*=|__MODEL__/.test(html),'expected a self-contained HTML');
const script=html.split('<script>')[1].split('</script>')[0];
const packed=script.match(/atob\('([a-zA-Z0-9+/=]+)'\)/)[1];
const {parts}=JSON.parse(zlib.gunzipSync(Buffer.from(packed,'base64')));
const groups=['face','hair','cloth','fixed'];
const total=(list,after)=>list.reduce((s,p)=>s+((after&&p.after)||p).indices.length/3,0);
for(const part of parts){
 assert(groups.includes(part.role));
 assert(/^#[0-9a-f]{6}$/i.test(part.color));
 for(const mesh of [part,part.after].filter(Boolean)){
  assert(mesh.positions.length>0&&mesh.positions.length===mesh.normals.length);
  for(const rows of [mesh.positions,mesh.normals])assert(rows.every(v=>v.length===3&&v.every(Number.isFinite)));
  assert(mesh.indices.length>0&&mesh.indices.length%3===0);
  assert(mesh.indices.every(n=>Number.isInteger(n)&&n>=0&&n<mesh.positions.length));
 }
 if(part.role==='fixed')assert(!part.after);
}
// The canvas stub captures the real RGBA output before the browser's scaling.
let pending=null,resize,width=218,height=208;
class Element{
 constructor(){this.textContent='';this.nodes=[];this.attrs={}}
 append(child){this.nodes.push(child)}
 setAttribute(name,val){this.attrs[name]=val}
 getBoundingClientRect(){return {width,height}}
 getContext(type){
  assert.equal(type,'2d');
  return {
   createImageData:(width,height)=>({width,height,data:new Uint8ClampedArray(width*height*4)}),
   putImageData:im=>{this.pixels=Buffer.from(im.data)}
  };
 }
 querySelectorAll(selector){assert.equal(selector,'canvas');return canvases}
 focus(){}
 setPointerCapture(){}
 get valueAsNumber(){return +this.value}
 get clientWidth(){return width}
}
const ids={},canvases=[],angles=[];
for(const [,id] of html.matchAll(/\bid="(\w+)"/g))ids[id]=new Element();
for(const unused of html.matchAll(/<canvas\b/g))canvases.push(new Element());
for(const [,pose] of html.matchAll(/data-pose="(\w+)"/g))angles.push(Object.assign(new Element(),{dataset:{pose}}));
assert.equal(canvases.length,2);
assert.deepEqual(angles.map(b=>b.dataset.pose),['all','face','hair','cloth','side']);
const document={
 querySelectorAll(selector){assert.equal(selector,'[data-pose]');return angles},
 getElementById:id=>ids[id],
 createElement:()=>new Element(),
};
const tick=()=>{
 assert(pending,'expected a scheduled draw');
 const callback=pending;pending=null;callback(performance.now()+40);
};
const impl=new Function('document','requestAnimationFrame','ResizeObserver',
 script+';return {ready,state:()=>({pose,yaw,pitch,wire,rotating,zoom})}')(
 document,cb=>{pending=cb;return 1},class{constructor(cb){resize=cb} observe(){}});
const numbers=text=>text.replace(/[\u00a0\u202f ]/g,'').match(/\d+/g).map(Number);
const pixels=()=>canvases.map(c=>c.pixels);
function visible(){
 for(const c of canvases){
  assert.equal(c.pixels.length,c.width*c.height*4);
  let count=0;
  for(let n=3;n<c.pixels.length;n+=4)count+=Number(c.pixels[n]>0);
  assert(count>c.width*c.height*.06,'empty frame');
 }
}
async function test(){
 await impl.ready;
 assert.equal(ids.notice.hidden,true);
 const initial=impl.state(),first=pixels();
 assert(!initial.rotating&&!initial.wire&&pending===null);
 assert.deepEqual(numbers(ids.before.textContent),[total(parts,false)]);
 assert.deepEqual(numbers(ids.after.textContent),[total(parts,true)]);
 for(const [index,role] of groups.entries()){
  const xs=parts.filter(p=>p.role===role),a=total(xs,false),b=total(xs,true);
  assert(a>0&&(role==='fixed'?b===a:b>a),role);
  assert.deepEqual(numbers(ids.counts.nodes[index].nodes[0].textContent),[a,b]);
  console.log(role,a,'->',b);
 }
 for(const button of angles){
  button.onclick();tick();visible();
  assert.equal(impl.state().pose,button.dataset.pose);
  assert.equal(button.attrs['aria-pressed'],'true');
  assert.equal(angles.filter(b=>b.attrs['aria-pressed']==='true').length,1);
  assert(!canvases[0].pixels.equals(canvases[1].pixels),'before and after look identical');
  if(button!==angles[0])assert(!canvases[0].pixels.equals(first[0]));
 }
 const solid=pixels();
 ids.grid.onclick();tick();assert(impl.state().wire);
 pixels().forEach((frame,i)=>assert(!frame.equals(solid[i])));
 ids.spin.onclick();tick();assert(impl.state().yaw>Math.PI/2);
 ids.spin.onclick();tick();assert(!impl.state().rotating&&pending===null);
 const c=canvases[1],beforeDrag=pixels();
 c.onpointerdown({button:0,pointerId:10,clientX:0,clientY:100});
 c.onpointermove({pointerId:10,clientX:36,clientY:150});
 c.onpointerup({pointerId:10});tick();
 assert(impl.state().yaw>2&&impl.state().pitch>0);
 pixels().forEach((frame,i)=>assert(!frame.equals(beforeDrag[i])));
 ids.scale.value=135;ids.scale.oninput();tick();
 assert.equal(impl.state().zoom,1.35);assert.equal(ids.value.value,'135%');
 const previous=impl.state().yaw;
 ids.stage.onkeydown({key:'ArrowRight',preventDefault(){}});tick();
 assert(impl.state().yaw>previous);
 ids.reset.onclick();tick();
 assert.deepEqual(impl.state(),initial);
 pixels().forEach((frame,i)=>assert(frame.equals(first[i])));
 width=164;height=232;resize();tick();
 for(const button of angles){button.onclick();tick();visible()}
 assert.equal(pending,null);
 console.log('PASS: embedded gzip geometry, triangle totals, 5 desktop and 5 mobile poses, wireframe, rotation, drag, keyboard, zoom, exact reset.');
}
test().catch(error=>{console.error(error);process.exitCode=1});
