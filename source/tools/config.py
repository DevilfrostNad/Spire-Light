from pathlib import Path
import json
from version import VERSION as v
lamps=[
 ('lhr_lit01','panel',[1.0,0.756,0.559],4.15,1.08,0.20,False),
 ('lhr_lit02','point',[0.77,0.916,1.0],4.10,1.04,None,False),
 ('lhr_panl01','faint',[0.68,0.875,1.0],2.25,0.46,0.20,False),
 ('lhr_panl02','faint',[0.92,0.97,1.0],2.10,0.42,None,True),
 ('lhr_panl03','faint',[0.90,0.96,1.0],2.30,0.44,0.20,True),
 ('lhr_red01','panel',[1.0,0.48,0.305],4.15,0.94,0.20,False),
 ('lhr_trim03','faint',[0.77,0.91,1.0],2.10,0.45,None,False),
 ('lhr_wall01','strip',[0.925,0.977,1.0],4.65,1.01,None,False),
]
def settings(d):
 return ''.join(f'{k} = {json.dumps(value,ensure_ascii=False)}\n' for k,value in d.items())
kinds='schema_version = 1\n'
for texture,form,colour,reach,strength,cone,tint in lamps:
 kind=dict(texture=texture,on='room',form=form,colour=colour,reach=reach,strength=strength)
 if cone is not None:kind['cone']=cone
 if tint:kind['tint']=True
 kinds+='\n[[kind]]\n'+settings(kind)
for name in ['Full','Lite']:
 full=name=='Full'
 tag=name.lower()
 other='lite' if full else 'full'
 root=Path('work')/tag
 def save(file,s):
  (root/file).write_text(s.strip()+'\n',encoding='utf-8')
 desc='Рельеф палубы, лак, объёмный свет, свечение приборов и материалы корабля.' if full else 'Облегчённые материалы палубы, дверей и стен, свет и свечение приборов.'
 save('mod.toml',f'''[mod]
id = "spire-light-{tag}"
name = "Spire Light - {name}"
version = "{v}"
game = "k1"
tier = 1
engine_api = "0.4"
repository = "https://github.com/DevilfrostNad/Spire-Light"
description = "Эндар Спайр. {desc}"
redistributable = false

[requires]
conflicts = ["spire-light-{other}"]

[capabilities]
assets = true
lighting = true''')
 save('lighting/kinds.toml',kinds)
 for s in sorted((root/'override').glob('*.tga')):
  k=s.stem.rsplit('_',1)[1]
  if k=='h':save(s.with_suffix('.txi').relative_to(root),'parallax_depth 0.0')
  if k=='e':save(s.with_suffix('.txi').relative_to(root),'emissive_strength 0.0')
  if full and k=='rm' and s.stem[4:7] in ('dor','flr','wal','pan'):
   save(s.with_suffix('.txi').relative_to(root),'clear_coat 0.0')
 for second in (False,True):
  module='end_m01ab' if second else 'end_m01aa'
  d=dict(exposure_bias=-0.02 if second else 0.04,
         bloom_strength=0.134 if second else 0.118,
         pbr_specular=1.06 if second else 1.09,
         ao_strength=1.06 if second else 1.08)
  if full:
   d.update(ssr_strength=1.05 if second else 1.08,volumetrics_strength=1.09 if second else 1.03)
  s=f'# Spire Light / {name} / {module}\n'+settings(d)
  if full:
   s+='\n[fog_grid]\n'+settings(dict(density=0.0076 if second else 0.0052,gain=0.96 if second else 0.91,
                 reach=1.13, core=0.36, anisotropy=0.30 if second else 0.24, far=44.0, history=0.78))
   s+='\n[weather]\n'+settings(dict(air='plain',wind=[0.1,0.04],wisps=0.09 if second else 0.055,
             colour=[1.0,0.825,0.69] if second else [0.785,0.915,1.0]))
  def add(tex,**kwargs):
   return f'\n[texture.lhr_{tex}]\n'+settings(kwargs)
  if full:
   for i in [1,2]:
    s+=add('flr0'+str(i),parallax_depth=0.010 if i==1 else 0.008, parallax_shadow=0.58,
      parallax_fade_near=5.0,parallax_fade_far=13.0,height_occlusion=0.40,height_lamp_shadows=0.49,
      height_occlusion_specular=0.55,height_occlusion_reach=2.0,clear_coat=0.86,
      clear_coat_roughness=0.155,paint_roughen=0.08,clear_coat_highlight=0.84)
   for i in [1,2]:
    s+=add('dor0'+str(i),clear_coat=0.74,clear_coat_roughness=0.205 if i==1 else 0.255,paint_roughen=0.07,clear_coat_highlight=0.75)
   for i in range(1,10):
    s+=add('wall0'+str(i),clear_coat=0.68,clear_coat_roughness=0.245,paint_roughen=0.07,clear_coat_highlight=0.71)
  for i,t in enumerate([1.05,0.91,0.99] if second else [1.12,0.97,1.03],1):
   extra=dict(clear_coat=0.69,clear_coat_roughness=0.23,paint_roughen=0.055,clear_coat_highlight=0.59) if full else {}
   s+=add('panl0'+str(i),emissive_strength=t,**extra)
  s+=add('lit01',emissive_strength=1.22 if second else 1.02)
  s+=add('lit02',emissive_strength=0.90 if second else 1.04)
  save(f'looks/{module}.toml',s)
