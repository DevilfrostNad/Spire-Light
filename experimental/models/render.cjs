/** Render both post-subdivision views of the original portrait.
 *  node render.cjs image.json out.png
 *  Input parts may carry an optional {after:{positions,normals,indices}} block.
 */
const fs = require('node:fs');
const sharp = require('sharp');
const [input = 'bust.json', output = 'out.png'] = process.argv.slice(2);
const parts = JSON.parse(fs.readFileSync(input, 'utf8')).parts;
const aa = +(process.env.AA || 2);
const W = 800, H = 650, width = W * aa, height = H * aa;
const clamp = x => Math.max(0, Math.min(1, x));
const lerp = (a,b,t) => a+(b-a)*t;
const rad = d => d*Math.PI/180;
const smooth = x => clamp(x)**2*(3-2*clamp(x));

function draw(yaw, pitch, wire) {
    const n = width*height;
    const zbuf = new Float32Array(n).fill(-Infinity);
    const color = Buffer.alloc(n*3);
    const ca=Math.cos(rad(yaw)), sa=Math.sin(rad(yaw));
    const cb=Math.cos(rad(pitch)), sb=Math.sin(rad(pitch));
    const scale = height/.382, dx = width/2+(wire?20:-8)*aa;
    const dy = (wire?.267:.264)*scale;
    function rotate([x,y,z]) {
        const xx=x*ca+z*sa, zz=z*ca-x*sa;
        return [xx,y*cb-zz*sb,zz*cb+y*sb];
    }

    const layers = parts.map(p => {
        const g=p.after||p;
        return {
            pts:g.positions.map(rotate).map(([x,y,z])=>[x*scale+dx,dy-y*scale,z*scale]),
            normals:g.normals.map(rotate),
            tris:g.indices,
            kind:p.role, rgb:Array.from(Buffer.from(p.color.slice(1),'hex'))
        }
    });
    for (const {pts,normals,tris,kind,rgb} of layers) {
        const glint=kind==='hair' ? 1.25 : kind==='face'? .52 : .72;
        const [red,green,blue]=rgb;
        for(let i=0;i<tris.length;i+=3) {
            const ia=tris[i],ib=tris[i+1],ic=tris[i+2];
            const [x0,y0,z0]=pts[ia],[x1,y1,z1]=pts[ib],[x2,y2,z2]=pts[ic];
            const [nx0,ny0,nz0]=normals[ia],[nx1,ny1,nz1]=normals[ib],[nx2,ny2,nz2]=normals[ic];
            const d=(x1-x0)*(y2-y0)-(y1-y0)*(x2-x0);
            if (d>=0) continue;
            const xmin=Math.max(0,Math.floor(Math.min(x0,x1,x2))), xmax=Math.min(width-1,Math.ceil(Math.max(x0,x1,x2)));
            const ymin=Math.max(0,Math.floor(Math.min(y0,y1,y2))), ymax=Math.min(height-1,Math.ceil(Math.max(y0,y1,y2)));
            const e0=-d/(aa*Math.hypot(x1-x2,y1-y2)),e1=-d/(aa*Math.hypot(x0-x2,y0-y2)),e2=-d/(aa*Math.hypot(x0-x1,y0-y1));
            const wireWidth=Math.min(.58,Math.sqrt(-d)/aa*.054);
            for(let y=ymin;y<=ymax;++y) for(let x=xmin;x<=xmax;++x) {
                const t=((x-x0)*(y2-y0)-(y-y0)*(x2-x0))/d;
                const u=((x1-x0)*(y-y0)-(y1-y0)*(x-x0))/d;
                const v=1-u-t;
                if(t<0||u<0||v<0)continue;
                const id=y*width+x;
                const z=z0*v+z1*t+z2*u;
                if(z<zbuf[id])continue;
                zbuf[id]=z;
                let X=nx0*v+nx1*t+nx2*u, Y=ny0*v+ny1*t+ny2*u, Z=nz0*v+nz1*t+nz2*u;
                const inv=1/Math.sqrt(X*X+Y*Y+Z*Z);
                X*=inv; Y*=inv; Z*=inv;
                const key=clamp((wire?-.44:.53)*X+.61*Y+.59*Z);
                const rim=clamp((wire?-.47:-.82)*X+.32*Y-.47*Z);
                const gold=clamp(.80*X+.46*Y-.39*Z);
                const bounce=clamp(.62*Z-.47*Y-.57*X);
                const spec=glint*37*Math.pow(clamp(.297*X+.342*Y+.891*Z),28);
                const f=.37+.78*key+.11*Y;
                const edge=rim**2*1.26;
                const copper=gold**3;
                let r=red*(f*1.07+.08*bounce)+spec+edge*71+copper*122;
                let g=green*(f+.22*bounce)+spec*.85+edge*165+copper*88;
                let b=blue*(f*.94+.39*bounce)+spec*.65+edge*226+copper*50;
                if(wire) {
                    const weight=smooth((x/aa-328+(y/aa-315)*.18)/125);
                    const lineD=Math.min(v*e0,t*e1,u*e2);
                    const line=smooth((wireWidth+.37-lineD)/.72);
                    const ink=(kind==='fixed'?.46:.86)*line;
                    const luma=.3*r+.55*g+.15*b;
                    r=lerp(r,lerp(11+.20*luma,113,ink),weight);
                    g=lerp(g,lerp(31+.31*luma,209,ink),weight);
                    b=lerp(b,lerp(46+.43*luma,248,ink),weight);
                }
                color[3*id]=Math.min(255,r);
                color[3*id+1]=Math.min(255,g);
                color[3*id+2]=Math.min(255,b);
            }
        }
    }
    const taps=[];
    for (let k=0;k<22;k++) {
        const r=(2+27*(k/22)**1.6)*aa, phi=k*2.399963;
        taps.push([Math.round(Math.cos(phi)*r)+width*Math.round(Math.sin(phi)*r),r])
    }

    for(let y=0;y<height;y++)for(let x=0;x<width;x++) {
        const id=y*width+x, z=zbuf[id];
        const xx=x/aa, yy=y/aa;
        if(!Number.isFinite(z)) {
            const q=(xx-375)**2+(yy-320)**2;
            const glow=Math.exp(-q/68800);
            const grid=(Math.min(Math.abs((xx+20)%40-20),Math.abs((yy+20)%40-20))<.64?1:0)*glow;

            color[3*id]=9+glow*16+grid*6;
            color[3*id+1]=21+glow*38+grid*12;
            color[3*id+2]=34+glow*51+grid*14;
        } else {
            let occ=0;
            for (let k=0;k<taps.length;k++) {
                const [offset,r]=taps[k];
                const dz=zbuf[id+offset]-z;
                if(dz>.58*r && dz<aa*50)occ+=Math.min(1,(dz-.58*r)/r)*(1-dz/(aa*50));
            }
            const darken=1-.94*occ/taps.length;
            color[3*id]*=darken;
            color[3*id+1]*=darken;
            color[3*id+2]*=darken;
        }
    }
    return sharp(color,{raw:{width,height,channels:3}}).resize(W,H).png().toBuffer();
}
async function main() {
    const left=await draw(28,4,false), right=await draw(-79,1,true);
    const svg=Buffer.from(`<svg width="1600" height="740" xmlns="http://www.w3.org/2000/svg">
    <g font-family="DejaVu Sans" xml:space="preserve">
        <path d="M800 0V650M0 650H1600" fill="none" stroke="#30455b" stroke-width="2"/>
        <g font-size="21" font-weight="bold" letter-spacing="2">
          <text x="42" y="59" fill="#ffc76c">01<tspan fill="#5f8196"> / </tspan><tspan fill="#e1edf6">SURFACE</tspan></text>
          <text x="842" y="59" fill="#8de3ff">02<tspan fill="#5f8196"> / </tspan><tspan fill="#e1edf6">TOPOLOGY</tspan></text>
        </g>
        <path fill="#ffc76c" d="M57 677L60 691L76 695L60 698L57 713L54 698L39 695L54 691Z"/>
        <text x="95" y="704" font-size="28" font-weight="bold" fill="#ffd18a" letter-spacing="2">SPIRE LIGHT<tspan fill="#6c8ca0">  /  </tspan><tspan fill="#c6dbea" font-weight="normal">0.7.0</tspan></text>
        <text x="1556" y="704" text-anchor="end" font-size="24" letter-spacing="2.5" fill="#d4e5ef">CHARACTER MODELS<tspan fill="#f3bf74">  •  </tspan><tspan fill="#9fc6dc">TEST MESH</tspan></text>
    </g></svg>`);
    await sharp({create:{width:1600,height:740,channels:3,background:'#0f2234'}})
        .composite([{input:left,left:0,top:0},{input:right,left:800,top:0},{input:svg,left:0,top:0}])
        .png({compressionLevel:9}).toFile(output);
}
main().catch(e=>{console.error(e);process.exitCode=1;});
