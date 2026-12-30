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
enum {A=1};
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
 auto groove=[&](double d,double inner,double outer,double depth,double dirt){
   double w=band(d,inner,outer);
   m.h-=depth*w; m.cavity*=1-dirt*w;
   m.rough+=.09*w; m.coat*=1-w;
 };
 auto lip=[&](double d,double width,double amp){
   double t=band(d,0.,width);
   m.h+=amp*t; m.rough-=.071*t;m.metal+=.24*t;
 };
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
   m.rough=.377+.025*(k-1);m.metal=.36;m.coat=.41+.038*roll-.048*wear;
   double d=min(x,y);
   double cham=min(d,(x+y-.046)*.7071);
   double rail=step(.013,.019,d)*(1-step(.045,.054,d));
   m.rough-=.048*rail; m.metal+=.22*rail;m.coat*=1-.7*rail;
   groove(d,.003,.013,.54,.32);
   groove(cham-.058,.0009,.0052,.34,.23);
   lip(cham-.065,.0036,.076);
   double c=max(step(.072,.11,x)*step(.072,.11,y),0.);
   if(k==1){
     double strip=band(x-.183,.043,.053)*step(.135,.16,y);
     double dash=band(edge(28*v),.07,.19)*strip;
     m.h+=.114*dash;m.cavity-=.032*(1-dash)*strip;
     m.rough+=.137*strip-.067*dash;m.metal-=.21*strip;m.coat*=1-.69*strip;
     groove(x-.247,.0007,.003,.135*step(.18,.21,y),.075*step(.18,.21,y));
     m.rough-=.045*c*band(x-.44,.03,.17);
     bolt(x-.089,y-.089,.014);
   } else {
     double grout=min(abs(x-.5),abs(y-.5));
     groove(grout,.001,.0056,.27*c,.21*c);
     double strike=step(.118,.135,d)*(1-step(.438,.46,max(x,y)));
     double diamond=band(edge((a+b)*16),.026,.105)*band(edge((b-a)*16),.13,.37)*strike;
     m.h+=.055*diamond;m.rough+=.07*diamond;m.coat*=1-.52*diamond;
     bolt(x-.094,y-.094,.012);
     bolt(x-.46,y-.46,.0095);
   }
   m.h+=.0045*grain+.0034*fleck-.020*pits-.012*scratch;
 } else if(family=="dor"){
   m.rough=k==1?.40:.47;m.metal=.27;m.coat=k==1?.27:.22;
   double d=min(x,y);
   double seam=min(d,(x+y-.035)*.7071);
   groove(d,.001,.006,.27,.12);
   groove(seam-.034,.0008,.004,.26,.18);
   lip(seam-.040,.004,.06);
   bolt(x-.061,y-.061,.011);
   double border=band(x-.117,.019,.02)*step(.09,.109,y);
   double cross=band(edge(v*35),.035,.13)*border;
   m.rough+=.064*border;m.h-=.04*cross;m.cavity-=.057*cross;
   m.h+=.0048*grain+.0029*fleck-.013*pits-.008*scratch;
 } else if(family=="wall"){
   m.rough=.455+.041*(k%4);m.metal=.11+.038*(k%3);m.coat=.14+.032*(k%3);
   double d=min(x,y);
   groove(d,.001,.006,.19,.075);
   if(k==2||k==3||k==7||k==8){
     double seam=min(d,(x+y-.028)*.7071);
     groove(seam-.032,.001,.0054,.165,.105);
     lip(seam-.04,.0045,.045);
     bolt(x-.072,y-.072,.0105);
   }
   if(k%2==0) m.h+=.004*sin(tau*52*b);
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
     groove(edge(20*b)/20.,.002,.007,.15*comb,.18*comb);
   }
   m.h+=.0068*grain+.0042*fleck-.016*pits-.01*scratch;
 } else if(family=="panl"){
   m.rough=.285+.016*k;m.metal=.046;m.coat=.46;
   double screen=step(.01,.062,min(x,y));
   double scan=.5+.5*cos(tau*48*v);
   double cell=.5+.5*cos(tau*32*u);
   double emission=screen*(.062+.041*scan+.016*cell);
   m.red=emission*.32;m.green=emission*(k==2?.63:.80);m.blue=emission;
   m.h+=.0015*grain+.0016*fleck+.004*scan;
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
 Map half(bool normal=false,bool flatten=false) const {
   Map m(n/2);
   for(int j=0;j<m.n;j++)for(int i=0;i<m.n;i++){
     double c[4]={0};
     for(int y=0;y<2;y++)for(int x=0;x<2;x++){
       Pixel p=px[(2*j+y)*n+2*i+x];for(int d=0;d<4;d++)c[d]+=p[d]/(255.*4);
     }
     if(normal) {
       double len=sqrt(pow(c[0]-.5,2)+pow(c[1]-.5,2)+pow(c[2]-.5,2));
       for(int d=0;d<3;d++)c[d]=.5+.5*(c[d]-.5)/max(1e-6,len);
     }
     m.px[j*m.n+i]=rgba(c[0],c[1],c[2],flatten?1.:c[3]);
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
      if(suffix!="h")map.half(suffix=="n",suffix=="rm").write("work/lite"+base);
    };
    save(norm,"n");save(rm,"rm");
    if(relief)save(height,"h");
    if(glow)save(emit,"e");
 }
}
