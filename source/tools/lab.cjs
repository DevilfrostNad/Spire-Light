const fs = require("node:fs");
const assert=require("node:assert/strict");
const entries=[
  ['flr01','Рифлёная палуба'],['flr02','Палубные плиты'],
  ['dor01','Створка двери'],['wall02','Обшивка стены'],
  ['trim03','Окантовка'],['pipe01','Труба'],
  ['panl01','Панель приборов',1.32],['lit01','Светильник',1.02],
];
const path="work/full/override/";
function rgba(id,map,n){
 const f=path+id+'_'+map+'.tga';
 if(!fs.existsSync(f))return null;
 const src=fs.readFileSync(f),sz=src.readUInt16LE(12);
 assert.equal(src[2],2);assert.equal(src[16],32);assert.equal(src[17],8);assert.equal(sz,src.readUInt16LE(14));assert.equal(src.length,sz*sz*4+18);
 const r=sz/n;
 assert.equal(r,Math.floor(r));
 const tar=Buffer.alloc(n*n*4);
 for(let y=0,d=0;y<n;y++)for(let x=0;x<n;x++){
   let c=[0,0,0,0];
   for(let j=0;j<r;j++)for(let i=0;i<r;i++){
     let a=18+((y*r+j)*sz+x*r+i)*4;
     c[0]+=src[a+2];c[1]+=src[a+1];c[2]+=src[a];c[3]+=src[a+3];
   }
   for(let k=0;k<4;k++) c[k]/=r*r;
   if(map==='n'&&r>1){
    const len=Math.hypot(c[0]-127.5,c[1]-127.5,c[2]-127.5);
    for(let k=0;k<3;k++) c[k]=127.5*(1+(c[k]-127.5)/len);
   }
   for(let k=0;k<4;k++)tar[d++]=Math.round(c[k]);
 }
 return tar.toString('base64');
}
const data=entries.map(([key,label,glow=1])=>{
 const id='lhr_'+key, size=/^(flr|dor)/.test(key)?512:256;
 return {id,label,size,glow,n:rgba(id,'n',size),rm:rgba(id,'rm',size),h:rgba(id,'h',size),e:rgba(id,'e',size)};
});
const template=fs.readFileSync('lab-template.html','utf-8');
assert.equal(template.split("__MATERIALS_JSON__").length, 2);
const src=template.replace("__MATERIALS_JSON__",()=>JSON.stringify(data));
fs.writeFileSync('Spire-Light-Materials.html',src);
console.log(src.length, data.map(d=>d.id).join(', '));
