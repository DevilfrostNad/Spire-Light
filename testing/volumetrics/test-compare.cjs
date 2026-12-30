'use strict';
const fs=require('node:fs'),assert=require('node:assert/strict');
const html=fs.readFileSync(__dirname+'/compare.html','utf8');
assert(!/https?:\/\/|new WebSocket|fetch\(|innerHTML/.test(html));
const ids={};
for(const [,id] of html.matchAll(/ id="(\w+)"/g))ids[id]={setAttribute(k,v){this[k]=v}};
const stage=ids.stage;
stage.style={setProperty(k,v){assert.equal(k,'--cut');stage.cut=v}};
stage.getBoundingClientRect=()=>({left:80,width:800});
stage.setPointerCapture=id=>stage.pointer=id;
stage.hasPointerCapture=id=>id===stage.pointer;
const report={scene:'upper',module:'tar_m02ae',tick:375,cameras:[],pairs:{low:[],high:[]}};
for(let i=0;i<7;i++){
 report.cameras.push([108,95,9,i*30,-30,70]);
 for(const tier of ['low','high']){
   const budget=tier==='low'?10:16,off={candidates:25,selected:budget,visible:budget-2,nonzero:budget-3,budget,blades:0};
   const on={...off,visible:budget};
   report.pairs[tier].push({angle:i*30,off,on,identical:i===1,comparable:i!==0,delta:i===0?null:2,nonzero_delta:i===0?null:0});
 }
}
const script=html.split('<script>')[1].split('</script>')[0].replace('/*REPORT*/null',JSON.stringify(report));
new Function('document',script)({getElementById:name=>ids[name]});
assert.equal(stage.cut,'50%');
assert.equal(ids.left.src,'low-off-90.png');
assert.equal(ids.right.src,'low-on-90.png');
assert.match(ids.pose.textContent,/camera 108 95 9 90 -30 70/);
assert.equal(ids.delta0.textContent,'—');
assert.equal(ids.delta3.textContent,'+2');
ids.allLeft.onclick();assert.equal(stage.cut,'100%');
ids.allRight.onclick();assert.equal(stage.cut,'0%');
ids.reset.onclick();assert.equal(stage.cut,'50%');
stage.onpointerdown({isPrimary:true,pointerId:3,clientX:280});
assert.equal(stage.cut,'25%');
stage.onpointermove({pointerId:5,clientX:500});assert.equal(stage.cut,'25%');
stage.onpointermove({pointerId:3,clientX:900});assert.equal(stage.cut,'100%');
ids.position.value=33;ids.position.oninput();assert.equal(stage.cut,'33%');
for(const tier of ['low','high']){
 ids[tier].onclick();
 for(let i=0;i<7;i++){
   ids['angle'+i].onclick();
   assert.equal(stage.cut,'33%');
   assert.equal(ids.left.src,tier+'-off-'+i*30+'.png');
   assert.equal(ids.right.src,tier+'-on-'+i*30+'.png');
   assert.equal(ids.off.href,ids.left.src);
   assert.equal(ids.on.href,ids.right.src);
   assert.equal(ids['angle'+i]['aria-pressed'],'true');
   assert.equal(ids.onnonzero.textContent,tier==='low'?7:13);
   assert.equal(ids.onvisible.textContent,tier==='low'?10:16);
 }
}
assert(ids.next.disabled);ids.prev.onclick();assert(!ids.next.disabled);
ids.angle0.onclick();assert(ids.prev.disabled);assert.match(ids.status.textContent,/Разность не рассчитана/);
ids.next.onclick();assert.match(ids.status.textContent,/побайтно/);
ids.left.onerror();assert.equal(ids.notice.hidden,false);
ids.low.onclick();assert.equal(ids.notice.hidden,true);
console.log('PASS: 14 pairs, counters, controls, slider and warnings.');
