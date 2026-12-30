'use strict';
// Plot the central part of both synthetic scattering fields. Same false-colour
// scale for every panel. The runtime patch adds no colour correction.
const fs = require('node:fs');
const path = require('node:path');
const sharp = require('sharp');
const [folder, output] = process.argv.slice(2);
const width=1352, height=610, fieldHeight=202;
const palette=[[9,22,37],[16,49,73],[27,111,135],[69,179,187],[255,191,103],[255,243,210]];
function map(value) {
  const scale=Math.min(1,Math.sqrt(Math.max(0,value)/0.0014))*(palette.length-1);
  const a=Math.min(Math.floor(scale),palette.length-2),t=scale-a;
  return palette[a].map((v,i)=>Math.round(v+(palette[a+1][i]-v)*t));
}
function field(name) {
  const data=fs.readFileSync(path.join(folder,name+'.f32'));
  if(data.length!==640*360*4)throw Error('Missing samples');
  const bytes=Buffer.alloc(640*fieldHeight*3);
  for(let i=0;i<640*fieldHeight;i++){
    const c=map(data.readFloatLE(4*(i+640*(360-fieldHeight)/2)));
    bytes.set(c,3*i);
  }
  return {input:bytes,raw:{width:640,height:fieldHeight,channels:3}};
}
async function render() {
  let panel='<svg width="'+width+'" height="'+height+'" xmlns="http://www.w3.org/2000/svg" font-family="DejaVu Sans">';
  const text=(x,y,n,s,col,bold=false)=>{panel+='<text x="'+x+'" y="'+y+'" font-size="'+n+'" fill="'+col+'" font-weight="'+(bold?'700':'400')+'">'+s+'</text>'};
  const layers=[];
  for(const [x,side] of [[24,0],[688,1]]){
    text(x,39,26,side?'Spire Light':'KJK',side?'#ffd18a':'#a2def3',true);
    for(const [top,budget] of [[61,10],[305,16]]){
      const label=budget===10?'LOW    /    10':'HIGH   /    16';
      layers.push({...field(budget+'-'+side),left:x,top});
      text(x+16,top+29,16,label,'#b3c9df');
    }
  }
  text(24,552,18,'LOCAL SCATTERING     /     SYNTHETIC SCENE     /     0° YAW','#c9dfef',true);
  text(24,583,16,'Central 640 × 202 samples of each 640 × 360 field. Same scale in all panels.','#97b4ca');
  text(959,552,16,'INTENSITY    /    SQUARE ROOT SCALE','#c9dfef');
  for(let i=0;i<180;i++)panel+='<rect x="'+(960+2*i)+'" y="565" width="2" height="16" fill="rgb('+map((i/179)**2*0.0014).join(',')+')"/>';
  panel+='</svg>';
  layers.push({input:Buffer.from(panel),top:0,left:0});
  const data=await sharp({create:{width,height,channels:3,background:'#0e2032'}}).composite(layers).png({compressionLevel:9}).toBuffer();
  fs.writeFileSync(output,data,{flag:'wx'});
}
render().catch(e=>{console.error(e.message);process.exitCode=1});
