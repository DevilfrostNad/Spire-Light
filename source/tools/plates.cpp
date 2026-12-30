#include <tuple>
#include <algorithm>
#include <array>
#include <cmath>
#include <cstdint>
#include <cstdio>
#include <fstream>
#include <iostream>
#include <stdexcept>
#include <vector>
#include <string>
using namespace std;
using Pixel=array<unsigned char,4>;
constexpr double pi=3.141592653589793, tau=2*pi;
double sat(double a) {return clamp(a,0.,1.);}
double mix(double a,double b,double t){return a+(b-a)*t;}
double smooth(double t){t=sat(t);return t*t*(3-2*t);}
double step(double a,double b,double t){return smooth((t-a)/(b-a));}
double wrap(double a){return a-floor(a);}
double edge(double f){return abs(wrap(f+.5)-.5);}
double band(double x,double from,double to){return 1-step(from,to,abs(x));}
double noiseHash(int x,int y,int seed){
 uint32_t z=uint32_t(x)*0x878B719B+uint32_t(y)*0x8da6b343+uint32_t(seed)*0xd8163841;
 z^=z>>16;z*=0x7feb352d;z^=z>>15;z*=0x846ca68b;z^=z>>16;
 return (z>>8)*(2./16777216.)-1.;
}
double noise(double u,double v,int w,int h,int seed){
 u=wrap(u)*w;v=wrap(v)*h;int x=int(u),y=int(v);int x1=(x+1)%w,y1=(y+1)%h;
 return mix(mix(noiseHash(x,y,seed),noiseHash(x1,y,seed),smooth(u-x)),mix(noiseHash(x,y1,seed),noiseHash(x1,y1,seed),smooth(u-x)),smooth(v-y));
}
unsigned char quant(double n){return (unsigned char)round(255*sat(n));}
Pixel rgba(double r,double g,double b,double a=1){return {quant(r),quant(g),quant(b),quant(a)};}
struct M { double h=0,rough=.5,metal=.12,cavity=1,coat=0; double red=0,green=0,blue=0; };
struct Spec {string name;int size;string kind;int i;};
vector<Spec> collection(){
 vector<Spec> all;
 for(auto [kind,n,width]:vector<tuple<string,int,int>>{
   {"flr",2,1024},{"wall",9,512},{"trim",4,512},{"dor",2,1024},{"pipe",1,512},
   {"crate",1,512},{"tech",1,512},{"panl",3,256},{"lit",2,256}
 }) for(int i=1;i<=n;++i) all.push_back({"lhr_"+kind+"0"+to_string(i),width,kind,i});
 return all;
}
// Periodic surface fields in material space. UV origin is bottom left.
M material(const Spec& s,double u,double v,int seed){
 M m;const int k=s.i;const auto& family=s.kind;
 double a=u,b=v;
 if((k%2==0&&family=="trim")||(family=="wall"&&k%3==2))swap(a,b);
 double x=edge(a),y=edge(b);
 double grain=noise(a,b,13,181,seed+21)*.58+noise(a,b,36,367,seed+23)*.42;
 double wear=noise(u,v,6,6,seed)+.48*noise(u,v,13,15,seed+11)+.24*noise(u,v,40,44,seed+3);
 double fleck=noise(u,v,154,166,seed+35);
 double roll=noise(u,v,3,4,seed+9);
 double pits=step(.49,.97,noise(u,v,90,90,seed+31))*step(-.4,.51,wear);
 double scratch=step(.55,.93,noise(a,b+.003*sin(tau*a),19,363,seed+13))*step(-.63,.69,roll);
 // Mask all channels together. A groove with zero displacement must not
 // leave a rough line through the clear coat beyond the end of the cut.
 auto groove=[&](double d,double inner,double outer,double depth,double dirt,double mask=1.){
   double w=band(d,inner,outer)*mask;
   m.h-=depth*w; m.cavity*=1-dirt*w;
   m.rough+=.09*w; m.coat*=1-w;
 };
 auto lip=[&](double d,double width,double amp){
   double t=band(d,0.,width);
   m.h+=amp*t; m.rough-=.071*t;m.metal+=.24*t;
 };
 // The machined edges and the flexible seals have different responses to
 // light. Neither carries the transparent finish of the painted panels.
 auto bare=[&](double w,double roughness){
   w=sat(w);
   m.metal=mix(m.metal,.855,w);
   m.rough=mix(m.rough,roughness,w);
   m.coat*=1-w;
 };
 auto gasket=[&](double w){
   m.metal=mix(m.metal,.015,w);
   m.rough=mix(m.rough,.725,w);
   m.cavity*=1-.15*w;
   m.coat*=1-w;
 };
 const double scuff=step(.02,.84,wear+.27*fleck+.33*scratch);
 auto bolt=[&](double dx,double dy,double r){
   if(abs(dx)>r*1.35||abs(dy)>r*1.35)return;
   double d=hypot(dx,dy)/r;
   double rim=band(d-.87,.04,.22),socket=band(d,.8,1.19);
   double key=max(abs(dx),abs(dx)*.5+abs(dy)*.86602540378)/r;
   double cut=band(key,.21,.39);
   m.h-=(.32*rim+.11*socket+.37*cut);
   m.cavity*=1-(.24*rim+.17*socket+.39*cut);
   m.metal=mix(m.metal,.82,socket);
   m.rough=mix(m.rough,.34+.21*cut+.17*rim,socket);
   m.coat*=1.-socket;
 };
 if(family=="flr"){
   // An inset deck joint, shallow traction routes, and recessed fasteners.
   m.rough=.445+.022*(k-1);m.metal=.095;m.coat=.40+.038*roll-.048*wear;
   double d=min(x,y);
   double cham=min(d,(x+y-.046)*.7071);
   double rail=step(.013,.019,d)*(1-step(.045,.054,d));
   // A narrow bright wear edge, a duller rail, then a rubber expansion joint.
   bare(rail*(.80+.20*scuff),.35);
   bare(band(d-.025,.0012,.004),.245);
   gasket(band(d,.005,.012));
   groove(d,.003,.013,.54,.32);
   groove(cham-.058,.0009,.0052,.34,.23);
   lip(cham-.065,.0036,.076);
   bare(band(cham-.065,.001,.004)*(.65+.35*scuff),.335);
   const double c=step(.072,.11,x)*step(.072,.11,y);
   // Polishing changes reflectance only. It must not move any lettering
   // or introduce a ridge through the middle of the deck.
   double polished=c*step(.23,.41,x+.024*wear)*(.73+.19*roll-.23*pits);
   m.rough-=.113*polished;
   m.coat*=1-.38*polished;
   bare(c*scratch*scuff*.6,.37);
   if(k==1){
     double strip=band(x-.183,.043,.053)*step(.135,.16,y);
     double dash=band(edge(28*v),.07,.19)*strip;
     m.h+=.114*dash;m.cavity-=.032*(1-dash)*strip;
     gasket(strip*.86);
     m.rough-=.095*dash;
     groove(x-.247,.0007,.003,.135,.075,step(.18,.21,y));
     bolt(x-.089,y-.089,.014);
   } else {
     double grout=min(abs(x-.5),abs(y-.5));
     groove(grout,.001,.0056,.27,.21,c);
     bare(c*band(grout-.008,.00075,.003)*(.52+.39*scuff),.32);
     double strike=step(.118,.135,d)*(1-step(.438,.46,max(x,y)));
     double diamond=band(edge((a+b)*16),.026,.105)*band(edge((b-a)*16),.13,.37)*strike;
     m.h+=.055*diamond;m.rough+=.07*diamond;m.coat*=1-.52*diamond;
     bolt(x-.094,y-.094,.012);
     bolt(x-.46,y-.46,.0095);
   }
   m.h+=.0045*grain+.0034*fleck-.020*pits-.012*scratch;
 } else if(family=="dor"){
   m.rough=k==1?.435:.495;m.metal=.045;m.coat=k==1?.35:.26;
   double d=min(x,y);
   double seam=min(d,(x+y-.035)*.7071);
   groove(d,.001,.006,.27,.12);
   groove(seam-.034,.0008,.004,.26,.18);
   lip(seam-.040,.004,.06);
   double rim=step(.005,.010,d)*(1-step(.025,.030,d));
   bare(rim,.356);
   bare(band(seam-.040,.001,.0035)*(.75+.25*scuff),.28);
   gasket(band(d,.002,.006));
   // A pressure seal and two types of recessed metal guides. Restrict
   // the bright parts to narrow strips, leaving the central paint intact.
   const double run=step(.085,.112,y);
   const double guide=abs(x-(k==1?.113:.145));
   const double carrier=band(guide,.023,.027)*run;
   m.h-=.049*carrier;
   groove(guide-.025,.0008,.003,.154,.18,run);
   gasket(band(guide,.019,.024)*run);
   if(k==1){
     const double rib=band(edge(24*b),.15,.22)*band(guide,.012,.017)*run;
     m.h+=.10*rib;
     bare(rib,.335);
   }else{
     const double slide=band(guide-.010,.0035,.006)*run;
     m.h+=.085*slide;
     bare(slide,.271);
     groove(guide,.001,.004,.06,.12,run);
   }
   bare(band(guide-.031,.001,.004)*run*(.30+.7*scuff),.33);
   bolt(x-.061,y-.061,.011);
   m.h+=.0048*grain+.0029*fleck-.013*pits-.008*scratch;
 } else if(family=="wall"){
   m.rough=.471+.036*(k%4);m.metal=.041+.013*(k%3);m.coat=.15+.024*(k%3);
   double d=min(x,y);
   groove(d,.001,.006,.19,.075);
   if(k==2||k==3||k==7||k==8){
     double seam=min(d,(x+y-.028)*.7071);
     groove(seam-.032,.001,.0054,.165,.105);
     lip(seam-.04,.0045,.045);
     bare(band(seam-.041,.0015,.005)*(.50+.45*scuff),.345);
     bolt(x-.072,y-.072,.0105);
   }
   if(k%2==0) m.h+=.004*sin(tau*36*b);
   // Satin painted walls contrast with the machined frame and the
   // softer, dull polymer liners. No new geometry or signage.
   if(k==4||k==5||k==6){
     const double liner=step(.08,.14,d);
     m.rough+=.074*liner;
     m.metal*=1-.78*liner;
     m.coat*=1-.80*liner;
   }
   m.h+=.006*grain+.0037*fleck-.015*pits-.011*scratch;
 } else if(family=="trim"||family=="pipe"){
   m.rough=.302+.018*(k%3);m.metal=.68-.062*(k%3);m.coat=0;
   double ring=family=="pipe"?edge(3*a)*.3333333333:x;
   groove(ring,.001,.008,.28,.22);
   groove(ring-.025,.001,.006,.15,.13);
   lip(ring-.014,.006,.087);
   m.rough+=.087*band(ring,.015,.025);
   m.h+=.0075*grain+.0031*fleck-.021*pits-.015*scratch;
 } else if(family=="crate"||family=="tech"){
   m.rough=family=="crate"?.53:.43;m.metal=family=="crate"?.19:.39;
   double d=min(x,y);
   groove(d,.001,.009,.29,.145);
   groove(d-.061,.001,.007,.19,.146);
   bolt(x-.037,y-.037,.012);
   if(family=="tech"){
     double comb=band(x-.18,.05,.058)*step(.11,.14,y);
     groove(edge(20*b)/20.,.002,.007,.15,.18,comb);
     gasket(comb*.67);
   }
   m.h+=.0068*grain+.0042*fleck-.016*pits-.01*scratch;
 } else if(family=="panl"){
   // Restrict added light to different banks of frosted edge lenses.
   // The middle half of the UV square stays dark on all three overlays.
   // These are soft, static optical details without invented display text.
   const double side=k==2?y:x, along=k==2?u:v;
   const double margin=step(.073,.112,edge(along));
   const double broad=band(side-.126,.039,.096)*margin;
   const double cell=band(edge(along*(k==1?7:5)),.252,.423);
   const double focus=k==3?
       max(broad*cell,band(y-.094,.03,.065)*step(.25,.33,x)*.72):
       broad*(.24+.76*cell);
   double glass=step(.035,.07,min(x,y));
   double scan=.5+.5*cos(tau*(k==2?22:27)*along);
   double emission=focus*(.138+.026*scan);
   m.red=emission*(k==2?.54:.38);
   m.green=emission*(k==2?.73:.84);
   m.blue=emission;
   m.rough=mix(.563,.35+.015*k,glass)-.061*focus;
   m.metal=.021;m.coat=.35*glass;
   m.h+=.0013*grain+.0012*fleck+.003*focus*scan;
   groove(min(x,y),.001,.016,.093,.092);
 } else if(family=="lit"){
   m.rough=.38;m.metal=.04;m.coat=0;
   double lens=.5+.5*cos(tau*(k==1?32*b:28*a));
   double mesh=.5+.5*cos(tau*16*(a+b));
   double t=step(.016,.11,min(x,y))*(.164+.024*lens+.014*mesh);
   m.red=t*(k==1?1.:.77);m.green=t*(k==1?.82:.931);m.blue=t*(k==1?.63:1.);
   m.h+=.014*lens+.003*fleck;
 }
 double range=family=="lit"||family=="panl"?.40:1.;
 m.rough+=range*(.038*wear+.046*grain+.025*roll+.014*fleck+.057*pits-.047*scratch);
 m.metal+=range*(.016*wear-.009*roll+.024*grain+.086*scratch);
 m.cavity-=range*(.044*pits+.02*scratch);
 m.h+=range*(.004*wear+.003*roll);
 m.coat=sat(m.coat);
 return m;
}
struct Map{
 int n;
 vector<Pixel> px;
 Map(int size):n(size),px(size*size) {}
 // Box filter in the space of the quantity being sampled. For the Lite
 // roughness map, preserve part of the lost subpixel normal variance.
 Map half(const string& suffix,const Map& normals) const {
   Map m(n/2);
   for(int j=0;j<m.n;j++)for(int i=0;i<m.n;i++){
     double c[4]={0},mean[3]={0},rough2=0.;
     for(int y=0;y<2;y++)for(int x=0;x<2;x++){
       int index=(2*j+y)*n+2*i+x;
       const Pixel& p=px[index];
       for(int d=0;d<4;d++){
         const double value=p[d]/255.;
         c[d]+=.25*(suffix=="e"&&d<3?pow(value,2.2):value);
       }
       if(suffix=="rm"){
         const Pixel& nn=normals.px[index];
         const double nx=nn[0]-127.5,ny=nn[1]-127.5,nz=nn[2]-127.5;
         const double w=.25/sqrt(nx*nx+ny*ny+nz*nz);
         mean[0]+=nx*w;mean[1]+=ny*w;mean[2]+=nz*w;
         rough2+=.25*double(p[0])*p[0]/(255.*255.);
       }
     }
     if(suffix=="n") {
       double len=sqrt(pow(c[0]-.5,2)+pow(c[1]-.5,2)+pow(c[2]-.5,2));
       for(int d=0;d<3;d++)c[d]=.5+.5*(c[d]-.5)/max(1e-6,len);
     } else if(suffix=="e"){
       for(int d=0;d<3;++d)c[d]=pow(c[d],1./2.2);
     } else if(suffix=="rm"){
       const double variance=sat(1.-mean[0]*mean[0]-mean[1]*mean[1]-mean[2]*mean[2]);
       c[0]=min(.89,sqrt(rough2+min(.045,.28*variance)));
       c[3]=1.;
     }
     m.px[j*m.n+i]=rgba(c[0],c[1],c[2],c[3]);
   }
   return m;
 }
 void write(string path) const{
   ofstream out(path,ios::binary);
   out.exceptions(ios_base::badbit|ios_base::failbit);
   unsigned char h[18]={0,0,2};
   h[12]=h[14]=n&255; h[13]=h[15]=(n>>8);h[16]=32;h[17]=8;
   out.write((char*)h,18);
   vector<Pixel> bgra=px;
   for(auto& q:bgra)swap(q[0],q[2]);
   out.write((char*)bgra.data(),n*n*4);
 }
};
int main(){
 vector<Spec> list=collection();
 #pragma omp parallel for schedule(dynamic)
 for(size_t t=0;t<list.size();++t){
    Spec s=list[t]; int n=s.size;
    vector<M> field(n*n);
    for(int y=0;y<n;y++) for(int x=0;x<n;x++)field[y*n+x]=material(s,(x+.5)/n,(y+.5)/n,1729+int(t)*371);
    bool relief=s.kind=="flr";
    bool glow=s.kind=="lit"||s.kind=="panl";
    Map norm(n),rm(n),height(n),emit(n);
    auto h=[&](int x,int y){return field[((y+n)%n)*n+(x+n)%n].h;};
    double scale=(relief?.0078:s.kind=="dor"?.0069:s.kind=="trim"?.008:.009)*n*.5;
    for(int y=0;y<n;y++)for(int x=0;x<n;x++){
      int i=y*n+x;M m=field[i];
      double a=scale*(h(x-1,y)-h(x+1,y)),b=scale*(h(x,y-1)-h(x,y+1));
      double len=sqrt(a*a+b*b+1);
      norm.px[i]=rgba(.5+.5*a/len,.5+.5*b/len,.5+.5/len);
      rm.px[i]=rgba(clamp(m.rough,.20,.89),clamp(m.metal,.0,.93),clamp(m.cavity,.25,1.),1.-m.coat);
      if(relief){
       double v=(128+128*clamp(m.h,-.93,.235))/255.;
       height.px[i]=rgba(v,v,v);
      }
      if(glow)emit.px[i]=rgba(m.red,m.green,m.blue);
    }
    auto save=[&](Map& map,string suffix){
      string base="/override/"+s.name+"_"+suffix+".tga";
      map.write("work/full"+base);
      if(suffix!="h")map.half(suffix,norm).write("work/lite"+base);
    };
    save(norm,"n");save(rm,"rm");
    if(relief)save(height,"h");
    if(glow)save(emit,"e");
 }
}
