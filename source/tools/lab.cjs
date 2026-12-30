'use strict';
// Build from the staged TGA files, never from assets in a game install.
const fs=require('node:fs');
const {deflateSync}=require('node:zlib');
const assert=require('node:assert/strict');

const groups=[
  ['Палуба и двери', [['flr','Плита палубы'],['dor','Створка двери']]],
  ['Приборы и свет', [['panl','Приборная панель'],['lit','Светильник']]],
  ['Стены', [['wall','Обшивка стены']]],
  ['Отделка', [['trim','Окантовка']]],
  ['Оборудование', [['pipe','Труба'],['crate','Контейнер'],['tech','Технический блок']]]
];
const roots=['work/full','work/lite'];
function ids(root){
  return fs.readdirSync(root+'/override').filter(name=>name.endsWith('_n.tga')).map(name=>name.slice(0,-6)).sort();
}
const all=ids(roots[0]);
assert.deepEqual(ids(roots[1]),all);
assert.equal(all.length,25);
const records=groups.flatMap(([group,types])=>types.flatMap(([prefix,name])=>
  all.filter(id=>id.startsWith('lhr_'+prefix)).map(id=>({
    group,id,label:name+(['crate','tech','pipe'].includes(prefix)?'':' '+id.slice(-2))
  }))));
assert.deepEqual(records.map(m=>m.id).sort(),all);

// Read only numeric settings from generated [texture.*] sections. The two
// area profiles can differ, so use the named first compartment consistently.
function tuning(root){
  const sections={};
  let active;
  for(const raw of fs.readFileSync(root+'/looks/end_m01aa.toml','utf8').split(/\r?\n/)){
    const line=raw.split('#')[0].trim();
    if(line.startsWith('[')){
      const key=line.match(/^\[texture\.(lhr_\w+)\]$/);
      active=key?(sections[key[1]]={}):null;
    }else if(active){
      const kv=line.match(/^(\w+)\s*=\s*([-+.\deE]+)$/);
      if(kv&&Number.isFinite(+kv[2]))active[kv[1]]=+kv[2];
    }
  }
  return sections;
}
const configs=roots.map(tuning);

function tga(root,id,key){
  const file=root+'/override/'+id+'_'+key+'.tga';
  if(!fs.existsSync(file))return null;
  const buf=fs.readFileSync(file),width=buf.readUInt16LE(12);
  assert(buf[0]===0&&buf[1]===0&&buf[2]===2&&buf[16]===32&&buf[17]===8&&
    width===buf.readUInt16LE(14)&&buf.length===18+width*width*4,file);
  return {buf,width};
}
// Box filter before quantisation. Keep the TGA's lower-left origin, renormalise
// downsampled normals and preserve the original numeric channels at native size.
function sample({buf,width},size,key){
  const step=width/size,area=step*step;
  assert(Number.isInteger(step)&&step>=1);
  const rgba=Buffer.alloc(size*size*4);
  for(let y=0,d=0;y<size;y++)for(let x=0;x<size;x++){
    let r=0,g=0,b=0,a=0;
    for(let v=0;v<step;v++)for(let u=0;u<step;u++){
      const i=18+((y*step+v)*width+x*step+u)*4;
      r+=buf[i+2];g+=buf[i+1];b+=buf[i];a+=buf[i+3];
    }
    r/=area;g/=area;b/=area;a/=area;
    if(key==='n'&&step>1){
      const f=127.5/Math.max(1e-6,Math.hypot(r-127.5,g-127.5,b-127.5));
      r=127.5+(r-127.5)*f;g=127.5+(g-127.5)*f;b=127.5+(b-127.5)*f;
    }
    rgba[d++]=Math.round(r);rgba[d++]=Math.round(g);rgba[d++]=Math.round(b);rgba[d++]=Math.round(a);
  }
  return rgba;
}
function variant(id,idx){
  const root=roots[idx],cfg=configs[idx][id]||{};
  const keys=[],planes=[];
  const base=tga(root,id,'n'),source=base.width,size=Math.min(source,256);
  for(const key of ['n','rm','h','e']){
    const img=key==='n'?base:tga(root,id,key);
    if(!img){assert(key==='h'||key==='e',id);continue;}
    assert.equal(img.width,source,id);
    const rgba=sample(img,size,key);
    if(idx===1&&key==='rm')assert(rgba.every((c,i)=>i%4!==3||c===255),id);
    // Planar storage keeps constant channels cheap without re-encoding colours.
    for(let channel=0;channel<4;channel++){
      const bytes=Buffer.alloc(size*size);
      for(let j=0;j<bytes.length;j++)bytes[j]=rgba[j*4+channel];
      planes.push(bytes);
    }
    keys.push(key);
  }
  const bytes=deflateSync(Buffer.concat(planes),{level:6}).toString('base64');
  return {source,size,keys,bytes,glow:cfg.emissive_strength??1,coat:idx?0:cfg.clear_coat??0,
    gloss:cfg.clear_coat_roughness??0.16,paint:cfg.paint_roughen??0.12,highlight:cfg.clear_coat_highlight??1};
}
const data=records.map(m=>({...m,full:variant(m.id,0),lite:variant(m.id,1)}));
for(const [profile,count] of [['full',57],['lite',55]]){
  assert.equal(data.reduce((n,m)=>n+m[profile].keys.length,0),count);
}
const template=fs.readFileSync('lab-template.html','utf8');
assert.equal(template.split('__MATERIALS_JSON__').length,2);
const src=template.replace('__MATERIALS_JSON__',()=>JSON.stringify(data));
fs.writeFileSync('Spire-Light-Materials.html',src);
console.log('Spire Light / '+data.length+' materials, Full + Lite / '+Buffer.byteLength(src)+' bytes');
