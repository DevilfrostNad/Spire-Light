from version import VERSION
from pathlib import Path
import numpy as np
import struct, itertools, collections, hashlib, zipfile, tomllib, sys, os
def tom(p):return tomllib.loads(p.read_text(encoding="utf-8"))
def verify(root,full):
 manifest=tom(root/'mod.toml')
 assert manifest['mod']['version']==VERSION
 assert manifest['requires']['conflicts']==['spire-light-'+('lite' if full else 'full')]
 assert len(tom(root/'lighting/kinds.toml')['kind'])==8
 looks=[tom(root/'looks'/f'end_m01a{x}.toml') for x in 'ab']
 assert looks[0]!=looks[1] and all(('fog_grid' in lk)==full for lk in looks)
 d=root/'override'
 suffixes=collections.defaultdict(set)
 errmax=0.0
 digests=set()
 for p in sorted(d.glob('*.tga')):
  b=p.read_bytes()
  check=hashlib.sha256(b).digest()
  assert check not in digests, ('unexpected duplicate map', p)
  digests.add(check)
  assert b[:12]==b'\0\0\2'+bytes(9)
  w,h,bit,flags=struct.unpack_from('<HHBB',b,12)
  assert w==h and w in (128,256,512,1024) and bit==32 and flags==8 and len(b)==18+w*h*4
  pix=np.frombuffer(b,dtype='u1',offset=18).reshape(-1,4)
  bl,g,r,a=pix.T
  stem,ch=p.stem.rsplit('_',1)
  assert stem.startswith('lhr_') and len(p.stem)<=16
  suffixes[ch].add(stem)
  assert w==(1024 if stem[4:7] in ('dor','flr') else 256 if stem[4:7] in ('lit','pan') else 512)//(1 if full else 2)
  if ch!='rm':assert a.min()==255
  if ch=='n':
   f=pix[:,:3].astype('f')/127.5-1
   err=np.max(abs(np.linalg.norm(f,axis=1)-1))
   errmax=max(errmax,float(err))
   assert err<0.007 and bl.min()>127 and int(np.ptp(g))+int(np.ptp(r))>3,(p,err)
  elif ch=='rm':
   assert r.min()>=50 and r.max()<=228 and bl.max()>0 and g.max()>0 and np.ptp(r)>0
   assert (a.min()<255)==(full and stem[4:7] in ('flr','dor','wal','pan')),(p,a.min())
  elif ch=='h':
   assert full and np.array_equal(bl,g) and np.array_equal(r,g) and 0<=r.min()<100 and 128<=r.max()<=160
   print(p.name,'height',r.min(),r.max())
  elif ch=='e':
   assert 14<max(r.max(),g.max(),bl.max())<58 and r.min()==0
  else:raise ValueError(p)
  txi=p.with_suffix('.txi')
  assert txi.exists()==(ch in ('h','e') or (ch=='rm' and a.min()<255))
  if txi.exists():
   key,val=txi.read_text().split()
   assert key=={'rm':'clear_coat','h':'parallax_depth','e':'emissive_strength'}[ch] and float(val)==0.0
   for lk in looks: assert lk['texture'][stem][key]>0.0
 assert suffixes['n']==suffixes['rm'] and len(suffixes['n'])==25
 assert suffixes['h']==({'lhr_flr01','lhr_flr02'} if full else set())
 assert len(suffixes['e'])==5 and suffixes['e']<suffixes['n']
 assert len(list(d.glob('*.tga')))==(57 if full else 55)
 print('OK',root,'TGA. Max error of unit normals =',round(errmax,6),flush=True)
def pack(label):
 root=Path('work')/label.lower()
 verify(root,label=='Full')
 files=sorted(f for f in root.rglob('*') if f.is_file())
 out=Path('Spire-Light-'+label+'-'+VERSION+'.zip')
 with zipfile.ZipFile(out,'w',compression=zipfile.ZIP_DEFLATED,compresslevel=7,allowZip64=False) as z:
  for p in sorted(files,key=lambda p:(p.name!='mod.toml',p)):
   assert not p.is_symlink() and p.suffix in {'.toml','.tga','.md','.txi'}
   r=p.relative_to(root).as_posix()
   assert r.isascii() and '..' not in r and not r.startswith('/')
   entry=zipfile.ZipInfo(r,date_time=(2026,12,30,10,0,0))
   entry.create_system=3
   entry.external_attr=0o100644<<16
   z.writestr(entry,p.read_bytes(),compress_type=zipfile.ZIP_DEFLATED,compresslevel=7)
 with zipfile.ZipFile(out) as z:
  assert z.testzip() is None
  assert z.namelist()[0]=='mod.toml'
  assert len(z.namelist())==len(files)==len(set(f.lower() for f in z.namelist()))
  for p in files:assert z.read(p.relative_to(root).as_posix())==p.read_bytes()
  print(out,len(files),'files',out.stat().st_size,hashlib.sha256(out.read_bytes()).hexdigest(),flush=True)
for label in ['Full','Lite']:pack(label)
