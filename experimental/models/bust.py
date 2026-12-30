"""Generate an original stylised adult portrait for the geometry lab. No game data."""
import json
from math import sin,cos,pi,hypot,sqrt,tau,atan2
from pathlib import Path

parts=[]

def sub(a,b):
    return [x-y for x,y in zip(a,b)]
def add(a,b):
    return [x+y for x,y in zip(a,b)]
def scale(a,t):
    return [x*t for x in a]
def dot(a,b):
    return sum(x*y for x,y in zip(a,b))
def cross(a,b):
    return [a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0]]
def unit(a):
    s=hypot(*a)
    assert s>1e-10
    return scale(a,1/s)
def mix(a,b,t):
    return a+(b-a)*t
def clip(t):
    return max(0,min(1,t))
def lerp(points,t):
    if t<points[0][0]:
        return points[0][1]
    for (a,x),(b,y) in zip(points,points[1:]):
        if t<=b:
            return mix(x,y,(t-a)/(b-a))
    return points[-1][1]

def mesh(name,role,color,vs,uv,ts,seams=()):
    totals=[[0.,0.,0.] for v in vs]
    for a,b,c in ts:
        n=unit(cross(sub(vs[b],vs[a]),sub(vs[c],vs[a])))
        for i,j,k in ((a,b,c),(b,c,a),(c,a,b)):
            p,q=sub(vs[j],vs[i]),sub(vs[k],vs[i])
            angle=atan2(hypot(*cross(p,q)),dot(p,q))
            totals[i]=add(totals[i],scale(n,angle))
    for i,j in seams:
        totals[i]=totals[j]=add(totals[i],totals[j])
    part=dict(name=name,role=role,color='#'+color,positions=[[round(i*.001,6) for i in v] for v in vs],
          normals=[[round(i,6) for i in unit(v)] for v in totals],
          uv=[[round(i,5) for i in v] for v in uv],indices=[i for t in ts for i in t])
    parts.append(part)
    return part

def grid(name,role,color,w,h,fn,wrap=False,reverse=False):
    vs=[]
    uv=[]
    ts=[]
    seams=[]
    for j in range(h+1):
        for i in range(w+1):
            u,v=i/w,j/h
            vs.append(fn(i,j,u,v))
            uv.append([u,v])
            a=len(vs)-1
            if i<w and j<h:
                b,c,d=a+1,a+w+1,a+w+2
                for t in [(a,b,c),(c,b,d)]:
                    ts.append(t[::-1] if reverse else t)
        if wrap:
            seams.append((len(vs)-1-w,len(vs)-1))
    return mesh(name,role,color,vs,uv,ts,seams)

def loft(name,role,color,rows,w=22,reverse=False):
    def surf(i,j,u,v):
        y,x,depth,z=rows[j]
        return [x*sin(tau*u),y,z+depth*cos(tau*u)]
    return grid(name,role,color,w,len(rows)-1,surf,True,reverse)

def spline(points,n):
    arr=[]
    for i in range(n+1):
        s=(len(points)-1)*i/n
        k,t=int(s),s-int(s)
        a,b,c,d=[points[min(max(j,0),len(points)-1)] for j in (k-1,k,k+1,k+2)]
        arr.append([q+0.5*t*(r-p+t*(2*p-5*q+4*r-s+t*(3*(q-r)+s-p))) for p,q,r,s in zip(a,b,c,d)])
    return arr

def strand(name,role,color,points,count=8,around=7,origin=None,up=(0,0,1)):
    # x, y, z, width, thickness along a curved strand.
    arr=spline(points,count)
    frames=[]
    for j,p in enumerate(arr):
        n=unit(sub(arr[min(count,j+1)][:3],arr[max(j-1,0)][:3]))
        r=sub(p[:3],origin) if origin is not None else up
        s=unit(cross(n,r))
        t=unit(cross(s,n))
        frames.append((s,t))
    def point(i,j,u,v):
        s,t=frames[j]
        p=arr[j]
        return add(p[:3],add(scale(s,max(.10,p[3])*sin(tau*u)),scale(t,max(.10,p[4])*cos(tau*u))))
    return grid(name,role,color,around,count,point,True)

skin='b57553'
lip='9f5442'
shaded='8d4e39'
# y, width, ear depth, nape, sculpted depth from centre to temples
rows=[
(0,8,66,59,     72,72,72,72,72,71,71,70,69,67),
(4,20,61,44,    82,82,82,82,81,80,78,75,71,65),
(12,31,53,21,   88,88,88,87,87,85,83,79,73,65),
(21,43,38,-11,  89,89,89,88,88,86,83,79,72,60),
(29,52,21,-40,  86,86,86,86,86,84,81,76,68,51),
(36,56,12,-54,  88,88,88,87,86,83,80,75,66,45),
(42,59,9,-62,   89,89,88,87,86,83,79,74,63,41),
(48,60,7,-69,   89,89,88,87,86,84,80,74,61,38),
(55,61,6,-74,   89,90,89,87,86,84,79,73,60,37),
(62,62,5,-78,   90,91,90,89,87,84,80,74,61,37),
(67,63,5,-81,   98,96,98,94,88,84,81,75,63,39),
(71,64,5,-84,  106,104,101,96,88,84,82,76,65,41),
(76,65,5,-87,  113,111,103,97,88,85,83,78,67,43),
(81,66,5,-89,  114,111,101,94,87,85,83,79,68,44),
(87,68,4,-92,  109,105,97,90,86,85,84,81,69,45),
(94,71,4,-94,  102,99,93,88,85,84,83,80,70,45),
(101,73,3,-95,  97,94,89,84,80,79,78,76,68,44),
(106,74,2,-96,  94,92,87,81,77,75,73,71,64,41),
(112,74,1,-97,  92,90,85,80,75,73,71,69,62,39),
(117,73,0,-98,  91,89,86,82,79,77,74,71,62,39),
(123,72,-1,-99, 91,90,89,87,86,84,81,76,65,42),
(129,72,-2,-99, 92,92,92,91,90,89,85,79,68,43),
(137,72,-3,-99, 91,91,91,90,89,87,84,78,67,44),
(149,73,-4,-99, 89,89,89,88,87,85,82,76,65,42),
(164,74,-6,-97, 85,85,84,84,82,80,76,70,60,39),
(180,70,-8,-92, 74,74,74,73,72,69,64,57,48,30),
(193,61,-10,-83,60,60,59,59,58,56,51,46,38,23),
(205,46,-12,-67,40,40,40,40,39,37,35,31,25,12),
(214,27,-13,-45,15,15,15,15,15,14,13,11,8,1),
(217,4,-15,-19, -11,-11,-11,-11,-11,-11.3,-11.6,-12,-12.5,-13),
]
xs=[0,.077,.148,.215,.30,.43,.568,.703,.835,.944,1]
def head(i,j,u,v):
    y,w,a,b,*zs=rows[j]
    k=i-14
    r=abs(k)
    if r<=10:
        return [(-1 if k<0 else 1)*w*xs[r],y,(zs+[a])[r]]
    angle=(r-10)*pi/8
    return [(-1 if k<0 else 1)*w*cos(angle),y,a+(b-a)*sin(angle)]
face=grid('portrait','face',skin,28,len(rows)-1,head,True)
def cap_ring(name,role,color,ring,reverse=False):
    # Separate planar caps retain the hard edge and avoid degenerate poles.
    centre=[sum(v[i] for v in ring)/len(ring) for i in range(3)]
    wide=max(abs(v[0]-centre[0]) for v in ring)
    deep=max(abs(v[2]-centre[2]) for v in ring)
    vs=[centre]+ring
    uv=[(.5+(x-centre[0])/(wide*2),.5+(z-centre[2])/(deep*2)) for x,y,z in vs]
    ts=[(0,i+1,(i+1)%len(ring)+1) for i in range(len(ring))]
    mesh(name,role,color,vs,uv,[t[::-1] if reverse else t for t in ts])

cap_ring('chin','face',skin,[head(i,0,i/28,0) for i in range(28)],True)
def depth(x,y):
    # Evaluate the exact front triangles at x, y
    j=next(i for i,row in enumerate(rows[1:]) if row[0]>=y)
    v=(y-rows[j][0])/(rows[j+1][0]-rows[j][0])
    def point(k,t):
        return head(k,j+t,0,0)
    def xedge(k):
        return mix(point(k,0)[0],point(k,1)[0],v)
    i=next(k for k in range(4,24) if xedge(k+1)>=x)
    line=mix(point(i+1,0)[0],point(i,1)[0],v)
    left=mix(point(i,0)[2],point(i,1)[2],v)
    right=mix(point(i+1,0)[2],point(i+1,1)[2],v)
    mid=mix(point(i+1,0)[2],point(i,1)[2],v)
    if x<=line and line>xedge(i):
        return mix(left,mid,(x-xedge(i))/(line-xedge(i)))
    if xedge(i+1)>line:
        return mix(mid,right,(x-line)/(xedge(i+1)-line))
    return mid
# Eyes, lids and eyebrows follow the actual upper face.
def eye_y(t):
    return 109+2.2*t
def border(t,top):
    return eye_y(t)+(5.65 if top else -4.8)*(.035+sin(pi*t)**.86)*(1.08-.18*t)
def lens(x,y):
    t=(abs(x)-15)/35
    return 82.2-.29*(abs(x)-27)-.022*(abs(x)-31.0)**2-.052*(y-110)**2
def eye_z(x,y):
    return max(lens(x,y),depth(x,y)+.35)
for sign,side in [(-1,'left'),(1,'right')]:
    def eye(i,j,t,v):
        x=sign*(15+35*t)
        y=mix(border(t,False),border(t,True),v)
        return [x,y,eye_z(x,y)]
    grid('eye-'+side,'fixed','dac9af',12,4,eye,False,sign<0)
    cx,cy=sign*31.4-.8,111.7
    for name,color,r,off in [('rim','2a1a1b',6.25,.32),('iris','825334',5.36,.52),('pupil','161620',3.15,.72),('spark','fff6e3',1.14,.96)]:
        def circle(i,j,t,v):
            x0,y0=(cx-1.6,cy+1.6) if name=='spark' else (cx,cy)
            x=x0+r*.996*(2*t-1)
            k=(abs(x)-15)/35
            d=sqrt(max(0,r*r-(x-x0)**2))
            y=mix(max(y0-d,border(k,False)+.1),min(y0+d,border(k,True)-.15),v)
            return [x,y,eye_z(x,y)+off]
        grid(name+'-'+side,'fixed',color,10 if name!='spark' else 6,3 if r>3 else 2,circle)
    for upper in [False,True]:
        def lid(i,j,t,v):
            x=sign*(15+35*t)
            h=sin(pi*t)
            base=border(t,upper)
            y=base+(1 if upper else -1)*(1.05+(7.5 if upper else 7.7)*h**.65)*v
            z=(eye_z(x,base)+.26)*(1-v)+(depth(x,y)-.12)*v+h*sin(v*pi)*(.75 if upper else .05)
            return [x,y,z]
        grid(('upper' if upper else 'lower')+'-lid-'+side,'fixed', ('ac674c' if upper else skin),12,3,lid,False,(sign<0)==upper)
        # Blend the outer edge into the cheeks.
        eyelid=parts[-1]
        for k,pos in enumerate(eyelid['positions']):
            x,y,z=scale(pos,1000)
            n=unit([depth(x-.5,y)-depth(x+.5,y),depth(x,y-.5)-depth(x,y+.5),1])
            v=eyelid['uv'][k][1]
            f=(.1+.9*v**1.5) if upper else (.19+.81*v**.72)
            f*=clip((abs(x)-18)/7)
            old=eyelid['normals'][k]
            eyelid['normals'][k]=[round(c,6) for c in unit([mix(a,b,f) for a,b in zip(old,n)])]
        def lash(i,j,t,v):
            x=sign*(15+35*t)
            y=border(t,upper)+(1 if upper else -1)*((.13+sin(pi*t)**.5*(1.3 if upper else .52))*v-.23)
            return [x,y,eye_z(x,border(t,upper))+.56]
        grid(('upper' if upper else 'lower')+'-line-'+side,'fixed', ('362021' if upper else '7e4033'),12,1,lash,False,(sign<0)==upper)
    def brow(i,j,t,v):
        x=sign*(12+43*t)
        y=122.9+6.5*sin(2.61*t)-1.9*t*t+(.65+4.0*(1-t*t))*v + (1.3*sin(3*t) if sign>0 else 0)
        return [x,y,depth(x,y)+.86+sin(pi*v)*.62]
    grid('brow-'+side,'fixed','352021',12,2,brow,False,sign<0)
    def nostril(i,j,t,v):
        x=sign*(4.8+9.3*t)
        y=68.2+1.1*t+sin(t*pi)*1.8+(.3+1.55*sin(t*pi))*v
        return [x,y,depth(x,y)+.4]
    grid('nostril-'+side,'fixed','66382c',8,2,nostril,False,sign<0)
# Mouth
for p,name in enumerate(['bottom-lip','top-lip','mouth-line']):
    def mouth(i,j,t,v):
        x=(2*t-1)*25.0
        a=abs(x)/25
        sy=41.5-1.4*sin(a*pi)+1.4*a**3+.038*x
        size=.04+1-a**1.65
        if p==0:
            y=sy-7*size*(1-v)
            z=mix(0,2.1,v)+2.4*sin(pi*v)
        elif p==1:
            y=sy+(5.2+2.35*sin(2*pi*a))*size*v
            z=(2.6*(1-v)+2.8*sin(pi*v))
        else:
            y=sy+(v-.62)*(1.42*size+.18)
            z=4.4
        return [x,y,depth(x,y)+.36+z*size]
    grid(name,'fixed',['b86952','974936','5b2c26'][p],16,3 if p!=2 else 1,mouth)
# Ears
for sign,side in [(-1,'left'),(1,'right')]:
    def ear(i,j,t,v):
        sn,cs=sin(t*tau),cos(t*tau)
        rad,off=[(.05,-8),(.94,-4.8),(1.0,0),(.89,3.8),(.7,3.9),(.56,-.1),(.025,-.8)][j]
        xx=rad*(11+.8*sn)*cs
        return [sign*(72+xx*.78+off*.62+rad*3.6*sn),92+rad*sn*27,-.63*xx+off*.84+6-rad*6.2*sn]
    grid('auricle-'+side,'face',skin,12,6,ear,True,sign<0)
    strand('inner-ear-'+side,'fixed','874934',[(sign*74,80,7,1,.6),(sign*79,89,6,3,.9),(sign*77,99,4,2.25,1.35),(sign*74,104,4,1,.4)],5,5)
# Neck
loft('neck','face','a6684b',[(-107,65,58,-14),(-68,54,49,-16),(-20,46,46,-12),(21,44,49,-12),(48,49,57,-12)],18)
# Hair base
hair_dark='302328'
hair=['422c2a','54362e','48302e','3a2729','5c3c33']
def cap(i,j,u,v):
    a=tau*(u-.5)
    b=abs(a)
    cut=lerp([(0,166),(.43,167),(.72,159),(.91,144),(1.14,136),(1.3,96),(1.46,116),(1.68,117),(1.85,87),(2.32,61),(3.14,48)],b)
    ty=228
    y=mix(cut,ty,sin(v*pi/2)*.998)
    zc=-10
    k=max(.005,1-((max(135,y)-135)/96)**2)
    if y>215:
        k*=max(.014,(229-y)/14)
    rx=81.8*k**.455
    rz=(112 if cos(a)>0 else 102)*k**.47
    if y<100 and cos(a)<0:
        rz*=1-.16*((100-y)/55)
    return [sin(a)*rx-2*v+2.8*sin(2*a)*max(0,cos(a)),y,zc+cos(a)*rz+7.3*max(0,sin(abs(a)*2))**2]
grid('hair-base','hair',hair_dark,32,8,cap,True)
cap_ring('crown','hair',hair_dark,[cap(i,8,i/32,1) for i in range(32)])
# Thick swept locks. Width and depth taper independently.
locks=[
[(37,183,68,6,5),(21,199,76,15,12),(-14,204,76,20,15),(-49,193,63,18,14),(-70,166,43,9,10),(-78,135,31,.5,.5)],
[(38,184,70,6,6),(15,188,87,12,8),(-22,181,87,12,10),(-56,169,68,10,9),(-72,143,49,.55,.3)],
[(31,187,78,2,2),(15,183,90,8,6),(-16,175,89,7,6),(-39,166,79,6,5),(-57,150,68,.4,.3)],
[(34,190,57,9,6),(13,218,58,18,15),(-33,222,39,19,14),(-66,202,15,20,14),(-80,170,-4,12,9),(-79,122,-17,.5,.5)],
[(32,202,35,8,6),(9,230,25,18,12),(-29,226,0,20,11),(-63,209,-30,18,13),(-72,168,-50,13,9),(-76,119,-48,.5,.5)],
[(34,205,20,5,8),(18,227,-8,17,11),(-13,223,-41,18,10),(-45,193,-75,18,12),(-53,157,-86,10,8),(-54,108,-86,.35,.3)],
[(17,210,-28,9,6),(16,210,-60,19,13),(0,195,-85,21,10),(-10,157,-104,17,8),(-13,111,-105,13,6),(-14,69,-101,.5,.4)],
[(40,180,69,4,5),(56,186,63,12,9),(72,168,41,12,10),(80,142,18,10,8),(77,116,14,.2,.4)],
[(36,191,66,5,4),(54,198,49,15,10),(72,181,21,19,7),(79,151,-4,13,6),(81,118,-19,.3,.2)],
[(33,207,41,5,4),(49,211,17,16,10),(64,199,-22,17,10),(71,178,-43,17,9),(76,137,-52,10,4),(76,113,-52,.5,.4)],
[(23,220,15,6,4),(38,222,-14,18,9),(53,201,-52,12,11),(54,169,-78,14,9),(55,121,-82,8,8),(46,81,-84,.5,.3)],
[(46,182,70,3,3),(55,171,68,8,8),(65,155,56,10,8),(71,131,41,8,6),(72,92,32,.4,.3)],
[(-50,172,69,3,3),(-66,154,56,9,8),(-74,136,35,9,5),(-73,97,30,.4,.4)],
[(23,191,-68,2,4),(23,178,-90,17,9),(22,141,-102,16,8),(19,82,-104,8,5),(17,56,-99,.4,.3)]
]
for i,lock in enumerate(locks):
    strand('lock-%02d'%i,'hair',hair[[1,0,2,2,0,3,2,1,0,2,3,2,0,3][i]],lock,8 if len(lock)>5 else 7,7,(0,128,-10))
# Uniform
suit='244958'
suit_dark='142936'
suit_mid='396372'
trim='d99047'
loft('underlayer','cloth',suit_dark,[(-143,96,79,-10),(-77,77,65,-10),(-39,56,54,-8),(-27,52,52,-7),(-24,43,42,-7)],20)
# Shoulders and chest.
suit_rings=[(-224,246,131,-9,0),(-166,239,124,-9,5),(-130,225,112,-6,-2),(-101,202,104,-4,-16),(-81,162,94,-8,-21),(-65,98,79,-9,-7),(-55,67,61,-9,-3)]
def jacket(i,j,t,v):
    y,w,d,z,dip=suit_rings[j]
    a=(t-.5)*tau
    return [w*sin(a),y+dip*abs(sin(a)),z+d*cos(a)]
grid('jacket','cloth',suit,26,6,jacket,True)
# Two-tone open stand collar
collar=[(-115,117,95,-5,.08),(-85,102,83,-6,.16),(-49,79,72,-8,.29),(-13,72,65,-10,.40),(0,73,66,-10,.45),(0,64,59,-10,.45),(-25,58,55,-10,.4),(-65,58,58,-10,.18)]
def stand(i,j,t,v):
    y,w,d,z,gap=collar[j]
    a=mix(gap,tau-gap,t)
    return [w*sin(a),y-23*max(0,cos(a))**2+6*max(0,-cos(a)),z+d*cos(a)]
grid('collar','cloth',suit_mid,22,7,stand)
def welt(i,j,t,v):
    gap=.418+.02*v
    a=mix(gap,tau-gap,t)
    return [74.6*sin(a),-10+5.5*v-23*max(0,cos(a))**2+6*max(0,-cos(a)), -10+67.4*cos(a)]
grid('collar-piping','fixed',trim,22,1,welt)
for sign,side in [(-1,'left'),(1,'right')]:
    def fold(i,j,u,v):
        p=stand(0,j,0,0)
        q=stand(0,7-j,0,0)
        return [sign*mix(p[0],q[0],u),mix(p[1],q[1],u),mix(p[2],q[2],u)]
    grid('collar-fold-'+side,'cloth',suit,1,3,fold,False,sign>0)
    # The piping, lapels and shoulder cloth share the jacket's silhouette.
    def jacket_panel(i,j,t,v):
        a,b=[(.049,.69),(.05,.695),(.068,.72),(.13,.825),(.255,1.05),(.48,1.24),(.64,1.75)][j]
        ang=mix(a,b,t)
        y,w,d,z,dip=suit_rings[j]
        return [sign*(w+3.4)*sin(ang),y+dip*sin(ang)+(2 if j>=2 else 0),z+(d+3.5)*cos(ang)]
    grid('lapel-'+side,'cloth','31596a',6,6,jacket_panel,False,sign<0)
    def stripe(i,j,t,v):
        p=jacket_panel(i,j,.055+.09*t,v)
        return add(p,[sign*.8,1.4 if j>1 else 0,1.9])
    grid('lapel-stripe-'+side,'fixed',trim,1,6,stripe,False,sign<0)
    def pauldron(i,j,t,v):
        a=[.755,.752,.78,.87,1.10,1.50][j]
        u=mix(a,pi-a+.15,t)
        y,w,d,z,dip=suit_rings[j]
        return [sign*(w+5.0)*sin(u),y+sin(u)*dip+(3.8 if j>=2 else 0),z+cos(u)*(d+4.4)]
    grid('shoulder-'+side,'cloth',suit_dark,10,5,pauldron,False,sign<0)
    def patch(i,j,t,v):
        p=pauldron(i,2,.035+t*.24,0)
        q=pauldron(i,3,.035+t*.24,0)
        return add([mix(x,y,.18+.68*v) for x,y in zip(p,q)],[sign*2,1.5,1.4])
    grid('shoulder-trim-'+side,'fixed',trim,4,1,patch,False,sign<0)
cap_ring('jacket-hem','fixed',suit_dark,[jacket(i,0,i/26,0) for i in range(26)],True)
def placket(i,j,t,v):
    y,w,d,z,dip=suit_rings[j]
    return [(-1+2*t)*[10,10,10,12,16,19,21][j],y,z+d+1.6-1.25*abs(2*t-1)]
grid('placket','cloth',suit_dark,4,6,placket)
def zipline(i,j,t,v):
    p=placket(i,j,.44+.12*t,v)
    return add(p,[0,0,1.3])
grid('placket-braid','fixed','507887',1,6,zipline)
# Softly bevelled closure with a recessed centre.
def clasp(i,j,t,v):
    dy,wide,off=[(-8,12,0),(-6,15,2),(4,15,3),(7,12,1)][j]
    return [(t*2-1)*wide,-123+.88*dy,105-.46*dy+off-2*abs(t*2-1)**2]
grid('clasp','fixed','779394',6,3,clasp)
def inlay(i,j,t,v):
    dy=mix(-3,2,v)
    return [(2*t-1)*10,-123+.88*dy,108.5-.46*dy-.9*abs(t*2-1)**2]
grid('clasp-slot','fixed',suit_dark,4,1,inlay)
# Export
if __name__=='__main__':
    counts={role:sum(len(p['indices'])//3 for p in parts if p['role']==role) for role in ['face','fixed','hair','cloth']}
    print(counts,sum(counts.values()))
    Path(__file__).with_name('bust.json').write_text(json.dumps({'parts':parts},separators=(',',':'))+'\n')
