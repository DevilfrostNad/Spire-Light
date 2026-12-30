'use strict';
// Run with Node 18+ against the built HTML, with a minimal in-memory canvas.
const fs=require('node:fs'),assert=require('node:assert/strict');
const html=fs.readFileSync(process.argv[2]||'Spire-Light-Materials.html','utf8');
assert(!/https?:\/\/|new WebSocket|fetch\(|__MATERIALS_JSON__/.test(html));
const js=html.split('<script>')[1].split('</script>')[0];
const ids={};
function element(tag){
 const el={tag,attrs:{},classList:{toggle(k,b){el.raw=b}},children:[],
 append(...args){this.children.push(...args)},setAttribute(k,v){this.attrs[k]=v},
 getBoundingClientRect(){return{width:512,height:512,left:5,top:5}},
 setPointerCapture(i){this.p=i},hasPointerCapture(i){return this.p===i},
 getContext(){return{createImageData(w,h){return {width:w,height:h,data:new Uint8ClampedArray(w*h*4)}},putImageData(img){el.img=img}}}};
 return el;
}
for(const [,tag,attrs,id] of html.matchAll(/<(\w+)([^>]*? id="(\w+)"[^>]*)>/g)){
 const el=ids[id]=element(tag);el.value=attrs.match(/value="(\d+)"/)?.[1];
}
async function run(){
 const app=new Function('document','requestAnimationFrame',js+'\nreturn {ready,data,get:()=>active}')(
  {getElementById:name=>ids[name],createElement:element},cb=>cb());
 await app.ready;
 const {view,samples,views,reset,az,el,caption}=ids;
 assert.equal(samples.children.length,5);
 assert.equal(samples.children.flatMap(g=>g.children).length,25);
 assert.equal(views.children.length,8);
 for(const version of ['full','lite']){
  await ids[version].onclick();
  let emitted=0,heights=0,coated=0;
  for(let i=0;i<25;i++){
   samples.value=String(i);await samples.onchange();await views.children[0].onclick();
   assert(ids.error.hidden,ids.error.textContent);
   const m=app.get();assert(m);
   assert.equal(ids.file.textContent,app.data[i].id);assert.equal(view.img.width,m.size);
   assert.equal(m.size,Math.min(256,m.source));
   reset.onclick();const ref=Buffer.from(view.img.data);
   ids.right.onclick();assert.notEqual(Buffer.compare(ref,Buffer.from(view.img.data)),0);
   view.onpointerdown({isPrimary:true,clientX:261,clientY:261,pointerId:6});assert.equal(+el.value,90);
   reset.onclick();assert.equal(Buffer.compare(ref,Buffer.from(view.img.data)),0);
   assert.equal(+az.value,137);
   for(const [k,btn] of views.children.entries()){
    if(btn.disabled)continue;
    await btn.onclick();assert.equal(caption.textContent,btn.textContent);
    const dst=view.img.data;
    assert.equal(dst.length,m.size*m.size*4);
    assert(dst.every((v,n)=>n%4!==3||v===255));
    const off=(m.size-1)*m.size*4;
    if(k===1)assert.deepEqual([...dst.slice(0,3)],[...m.n.slice(off,off+3)]);
    if(k===5){coated++;assert.equal(dst[0],255-m.rm[off+3]);assert.equal(version,'full')}
    if(k===6||k===7){
     if(k===6)heights++;else emitted++;
     const plane=k===6?m.h:m.e;
     for(let row=0;row<m.size;row++)
      for(let x=0;x<m.size;x++){
       const src=((m.size-row-1)*m.size+x)*4,d=(row*m.size+x)*4;
       for(let c=0;c<3;c++)assert.equal(dst[d+c],plane[src+(k===6?0:c)]);
      }
     ids.gain.onclick();assert.notEqual(Buffer.compare(Buffer.from(dst),Buffer.from(view.img.data)),0);
     ids.gain.onclick();assert.equal(Buffer.compare(Buffer.from(dst),Buffer.from(view.img.data)),0);
    }
   }
  }
  assert.equal(heights,version==='full'?2:0);assert.equal(emitted,5);
  if(version==='lite')assert.equal(coated,0);else assert(coated>0);
  console.log(version,{coated,heights,emitted});
 }
 await ids.full.onclick();samples.value='0';await samples.onchange();await views.children[6].onclick();
 await ids.lite.onclick();assert.equal(caption.textContent,'Материал');assert(views.children[5].disabled&&views.children[6].disabled);
 await ids.prev.onclick();assert.equal(samples.value,'24');await ids.next.onclick();assert.equal(samples.value,'0');
 await Promise.all([ids.full.onclick(),ids.lite.onclick(),ids.next.onclick()]);
 assert.equal(ids.file.textContent,'lhr_flr02');assert.equal(app.get().coat,0);
 console.log('OK / 25 materials × 2 profiles, 8 modes, channels, light, navigation, rapid switches.');
}
run().catch(err=>{console.error(err);process.exitCode=1});
