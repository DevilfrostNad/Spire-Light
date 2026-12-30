#!/usr/bin/env python3
"""Read-only static check of the two Endar Spire packs for KJK v0.26.1.
Requires Python 3.11+. Checks a subset of KJK for these graphics-only packs.
No decoding of TGA pixel data, stock-game resources or native KJK execution.
"""
import argparse
import collections
import math
from pathlib import Path
import re
import sys
import tomllib

# crates/game/src/{visual_settings,material_maps,look_file}.rs
MAXF = 3.4028234663852886e38
UNIT, POS, ANY, NONNEG = (0, 1), (1.17549435e-38, MAXF), (-MAXF, MAXF), (0, MAXF)
MAT = {
    'emissive_strength': NONNEG, 'parallax_depth': NONNEG, 'parallax_shadow': UNIT,
    'parallax_fade_near': NONNEG, 'parallax_fade_far': NONNEG, 'height_occlusion': UNIT,
    'height_occlusion_reach': (0.1, 20), 'height_occlusion_specular': UNIT,
    'height_lamp_shadows': UNIT, 'clear_coat': UNIT, 'clear_coat_roughness': UNIT,
    'paint_roughen': UNIT, 'clear_coat_highlight': NONNEG,
}
VIS = {
    'exposure_bias': (-1, 1), 'bloom_strength': (POS[0], 0.30),
    'volumetrics_strength': (POS[0], 2), 'ssr_strength': (0.25, 1.5),
    'ao_strength': (0.25, 1.5), 'pbr_specular': (0.25, 1.5), 'rt_gi_strength': (POS[0], 3),
}
ROOT = {
    **VIS, **MAT, 'view_far': (100, 20000), 'fog_near': NONNEG, 'fog_far': POS,
    'height_fog_density': NONNEG, 'height_fog_floor_y': ANY, 'sky_fog_start': POS,
    'sky_fog_end': POS, 'sky_fog_most': UNIT, 'water_amount': UNIT, 'wetness': UNIT,
    'wet_darken': (0.1, 1), 'wet_highlight': (0, 16), 'wet_streaks': (0, 2),
    'puddle_band': NONNEG, 'dry_floor_roughness': UNIT, 'env_strength': NONNEG,
    'env_radius': POS, 'env_blur': NONNEG,
}
FOG = {
    'density': NONNEG, 'gain': NONNEG, 'reach': (0.25, 8), 'core': (0.05, 10),
    'beam': UNIT, 'beam_gain': NONNEG, 'beam_cone': (0, 0.99), 'anisotropy': (-0.9, 0.9),
    'far': (20, 1000), 'history': (0, 0.98), 'drop_core': (0.05, 10), 'steam_light': NONNEG,
}
HAZE = {
    'source': (0, 5000), 'source_fade': (1, 5000), 'sky_distance': (1, 10000),
    'blur': (0, .5), 'start': (0, 5000), 'density': UNIT, 'most': UNIT,
    'dim': UNIT, 'gain': (0,64), 'fill': (.001,1), 'ceiling': (.05,16), 'history': (0,.98),
}
MOD_ID = re.compile(r'(?![.-])[a-zA-Z0-9._-]{1,64}(?<![.-])')
RES = re.compile('[a-zA-Z0-9_]{1,16}')
COMPANION = re.compile(r'([a-z0-9_]{1,16})_(rm|n|h|e)\.(tga|txi)')
MODULES = ('end_m01aa', 'end_m01ab')
CAPS = ('rules records assets tsl_patch powers styles wasm inputs components ui '
        'view_wasm view_look_steer kv scripts sim_replace areas lighting maps ja_assets').split()
KIND_BOOL = 'lamp line gather tint always grow dark door'.split()
FORMS = 'point panel down strip faint glows'.split()
KIND_NUM = {'reach': POS, 'strength': NONNEG, 'cone': NONNEG, 'off': ANY, 'longest': ANY, 'lift': ANY}


class Check:
    def __init__(self, path, variant):
        self.path = path
        self.errors, self.warnings = [], []
        self.files = {}
        self.maps = collections.defaultdict(set)
        self.n_txi = self.n_kinds = self.n_looks = self.n_tex = 0
        self.variant = variant

    def error(self, msg):
        self.errors.append(msg)

    def verify(self, condition, msg):
        if not condition:
            self.error(msg)
        return bool(condition)

    def index(self):
        for p in sorted(self.path.rglob('*')):
            rel = p.relative_to(self.path).as_posix()
            lower = rel.casefold()
            if p.is_symlink():
                self.error(f'{rel}: symlink not supported')
                continue
            if not p.is_file():
                continue
            if lower in self.files:
                self.error(f'{rel}: case-insensitive duplicate of {self.files[lower]}')
            self.files[lower] = p
            if lower.startswith('looks/') and lower not in {f'looks/{m}.toml' for m in MODULES}:
                self.error(f'{rel}: unexpected look for this build')
            if lower.startswith('lighting/') and lower != 'lighting/kinds.toml':
                self.error(f'{rel}: unknown lighting file')
        if self.variant == 'auto':
            self.variant = 'full' if self.path.name.lower() == 'full' else 'lite' if self.path.name.lower() == 'lite' else 'generic'

    def read(self, rel):
        if rel not in self.files:
            self.error(f'{rel}: missing file')
            return {}
        try:
            src = self.files[rel].read_text(encoding='utf-8')
            doc = tomllib.loads(src)
            if not doc:
                self.error(f'{rel}: empty file')
            # KJK uses toml_edit::Item::as_table / as_array_of_tables.
            if rel.endswith('/kinds.toml') and doc.get('kind'):
                if not re.search(r'(?m)^\s*\[\[\s*kind\s*\]\]', src):
                    self.error(f'{rel}: use [[kind]] array of tables')
            if rel.startswith('looks/'):
                for line in src.splitlines():
                    if re.match(r'^\s*(?:texture|fog_grid|weather|sky_haze)\s*=\s*\{', line):
                        self.error(f'{rel}: use normal TOML tables, not inline tables')
            return doc
        except (OSError, UnicodeError, tomllib.TOMLDecodeError) as exc:
            self.error(f'{rel}: {exc}')
            return {}

    def table(self, obj, where, valid, required=()):
        if not isinstance(obj, dict):
            self.error(f'{where}: expected table')
            return {}
        for k in sorted(set(obj) - set(valid)):
            self.error(f'{where}: unknown or unsupported key {k!r}')
        for k in sorted(set(required) - set(obj)):
            self.error(f'{where}: missing {k}')
        return obj

    def num(self, x, where, bounds=ANY):
        lo, hi = bounds
        return self.verify(type(x) in (float, int) and lo <= x <= hi and math.isfinite(x),
                           f'{where}: {x!r} is not a finite number in [{lo}, {hi}]')

    def vec(self, a, where, size=3, bounds=ANY):
        if self.verify(isinstance(a, list) and len(a) == size, f'{where}: expected {size} numbers'):
            for i, x in enumerate(a):
                self.num(x, f'{where}[{i}]', bounds)

    def nums(self, d, where, limits):
        for k in sorted(d.keys() & limits.keys()):
            self.num(d[k], f'{where}.{k}', limits[k])

    def strings(self, value, where):
        if not self.verify(isinstance(value, list) and all(isinstance(s, str) and s.strip() for s in value),
                           f'{where}: expected list of non-empty strings'):
            return []
        items = [s.strip().lower() for s in value]
        self.verify(len(items) == len(set(items)), f'{where}: duplicate name')
        return items

    def manifest(self):
        doc = self.read('mod.toml')
        sections = {'requires': 'mods interfaces games conflicts', 'optional_requires': 'interfaces',
                    'order': 'after before optional_after'}
        self.table(doc, 'mod.toml', {'mod', 'capabilities', *sections}, ['mod'])
        required = 'id name version game engine_api'.split()
        allowed = required + 'schema_version tier redistributable authors description license repository replaces overrides'.split()
        d = self.table(doc.get('mod', {}), 'mod.toml [mod]', allowed, required)
        for k in required + ['license', 'repository', 'description']:
            if k in d:
                self.verify(isinstance(d[k], str) and (d[k].strip() or k == 'description'), f'[mod].{k}: expected string')
        mid, ver = str(d.get('id', '')).strip(), str(d.get('version', '')).strip()
        self.verify(MOD_ID.fullmatch(mid), f'[mod].id: invalid {mid!r}')
        self.verify(re.fullmatch('[a-zA-Z0-9.+_-]{1,32}', ver) and '..' not in ver, f'[mod].version: invalid {ver!r} for packaging')
        self.verify(d.get('game') == 'k1', '[mod].game must be "k1"')
        self.verify(d.get('engine_api') in ('0.1', '0.2', '0.3', '0.4'), '[mod].engine_api unsupported')
        if 'schema_version' in d:
            self.verify(type(d['schema_version']) is int and 0 <= d['schema_version'] < 4294967295, '[mod].schema_version invalid')
        if 'tier' in d:
            self.verify(type(d['tier']) is int and d['tier'] in (1, 2, 3), '[mod].tier invalid')
        if 'redistributable' in d:
            self.verify(type(d['redistributable']) is bool, '[mod].redistributable must be boolean')
        if 'license' in d:
            self.verify(re.fullmatch(r'(?=.*[a-zA-Z])[a-zA-Z0-9.+-]{1,64}', str(d['license'])), '[mod].license invalid')
        if 'repository' in d:
            url = str(d['repository'])
            self.verify(len(url) <= 200 and re.fullmatch(r'https://[\w~-]+(?:\.[\w~-]+)+(?:[:/][\w./~%:-]*)?', url, re.ASCII),
                        '[mod].repository invalid')
        for k in ('authors', 'replaces', 'overrides'):
            entries = self.strings(d.get(k, []), f'[mod].{k}')
            if k == 'replaces':
                self.verify(set(entries) <= {'ui.hud', 'ui.dialog'}, '[mod].replaces invalid')
        for section, keys in sections.items():
            items = self.table(doc.get(section, {}), section, keys.split())
            for key, raw in items.items():
                for v in self.strings(raw, f'[{section}].{key}'):
                    if key == 'interfaces':
                        valid = re.fullmatch(r'[a-z0-9_-]{1,32}\.[a-z0-9_-]{1,32}@[0-9]+', v)
                    elif key == 'games':
                        valid = v in ('ja', 'k1', 'tsl')
                    else:
                        valid = MOD_ID.fullmatch(v) and v != mid.lower()
                    self.verify(valid, f'[{section}].{key}: invalid or self reference {v!r}')
        caps = self.table(doc.get('capabilities', {}), '[capabilities]', CAPS)
        for key, val in caps.items():
            self.verify(type(val) is bool, f'[capabilities].{key}: not boolean')
            if val and key in ('view_wasm', 'wasm', 'sim_replace', 'scripts', 'view_look_steer', 'inputs', 'components'):
                self.error(f'[capabilities].{key} outside the data-only graphics pack')
        lighting = 'lighting/kinds.toml' in self.files
        if lighting or any(caps.get(k) for k in ('lighting', 'areas', 'maps', 'ja_assets')):
            self.verify(d.get('engine_api') == '0.4', 'level data requires engine_api = "0.4"')
        if lighting:
            self.verify(caps.get('lighting') is True, '[capabilities].lighting = true required')
        if not lighting and (caps.get('lighting') or self.variant in ('full', 'lite')):
            self.error('lighting/kinds.toml: missing')
        if any(f.startswith('override/') for f in self.files) and not caps.get('assets'):
            self.warnings.append('[capabilities].assets is false despite override files')
        return mid, ver

    def kinds(self):
        rel = 'lighting/kinds.toml'
        if rel not in self.files:
            return
        d = self.read(rel)
        self.table(d, rel, ('schema_version', 'kind'), ('schema_version', 'kind'))
        self.verify(type(d.get('schema_version')) is int and d.get('schema_version') == 1, f'{rel}: expected schema_version = 1')
        rows = d.get('kind')
        if not self.verify(isinstance(rows, list) and rows, f'{rel}: expected [[kind]] entries'):
            return
        seen = set()
        for i, row in enumerate(rows, 1):
            where = f'{rel} [[kind]] #{i}'
            allowed = {'texture', 'on', 'form', 'colour', 'lamps', 'reason', *KIND_BOOL, *KIND_NUM}
            row = self.table(row, where, allowed, ('texture', 'on'))
            name, on = row.get('texture'), row.get('on')
            self.verify(isinstance(name, str) and RES.fullmatch(name), f'{where}: invalid texture {name!r}')
            self.verify(on in ('room', 'placeable'), f'{where}: invalid on {on!r}')
            pair = (str(name).lower(), str(on))
            self.verify(pair not in seen, f'{where}: duplicate {pair}')
            seen.add(pair)
            for k in KIND_BOOL:
                if k in row:
                    self.verify(type(row[k]) is bool, f'{where}.{k} must be a boolean')
            if 'reason' in row:
                self.verify(isinstance(row['reason'], str), f'{where}.reason must be text')
            if row.get('lamp', True) is False:
                continue
            self.verify(row.get('form') in FORMS, f'{where}.form invalid')
            self.verify(row.get('lamps', 'bright') == 'bright', f'{where}.lamps invalid')
            self.vec(row.get('colour'), f'{where}.colour', bounds=NONNEG)
            self.table(row, where, row.keys(), ('strength', 'reach'))
            self.nums(row, where, KIND_NUM)
        self.n_kinds = len(seen)

    def overrides(self):
        for rel, path in self.files.items():
            if not rel.startswith('override/'):
                continue
            m = COMPANION.fullmatch(rel[9:])
            if not self.verify(m, f'{rel}: expected <texture>_(rm|n|h|e).tga or .txi'):
                continue
            name, suffix, ext = m.groups()
            if ext == 'tga':
                self.maps[name].add(suffix)
                self.verify(path.stat().st_size > 0, f'{rel}: empty TGA')
            else:
                self.n_txi += 1
                self.verify(rel[:-3] + 'tga' in self.files, f'{rel}: missing matching TGA')
                settings = set()
                for n, line in enumerate(path.read_text(encoding='utf-8-sig').splitlines(), 1):
                    words = line.split('#')[0].split('//')[0].split()
                    if not words:
                        continue
                    key = words[0].lower()
                    if key not in MAT:
                        if key not in ('mipmap','clamp','filter','downsamplemin','downsamplemax','islightmap','isbumpmap','gamma'):
                            self.warnings.append(f'{rel}:{n}: unverified TXI key {key}')
                        continue
                    self.verify(key not in settings, f'{rel}:{n}: duplicate {key}')
                    settings.add(key)
                    try:
                        val = float(words[1])
                    except (ValueError, IndexError):
                        self.error(f'{rel}:{n}: expected number for {key}')
                        continue
                    self.num(val, f'{rel}:{n}.{key}', MAT[key])
        self.verify(self.maps, 'no companion TGA files in override/')

    def weather(self, doc, where):
        limits = {'rain': UNIT, 'rise': (0.1, MAXF), 'height_floor': ANY,
                  'height_scale': NONNEG, 'wisps': UNIT, 'steam': NONNEG}
        curves = ('density', 'fog_near', 'fog_far', 'height_fog', 'sun')
        colors = ('colour', 'color', 'ambient', 'fog_colour', 'fog_color')
        chances = ('chance_rain', 'chance_snow', 'chance_lightning')
        weather = self.table(doc, where, {'air', 'wind', *limits, *curves, *colors, *chances})
        self.nums(weather, where, limits)
        if 'air' in weather:
            self.verify(str(weather['air']).lower() in 'plain none mist rain dust sand snow ash'.split(), f'{where}.air invalid')
        if 'wind' in weather:
            self.vec(weather['wind'], where + '.wind', size=2)
        for k in chances:
            if k in weather:
                self.verify(type(weather[k]) is int and 0 <= weather[k] <= 100, f'{where}.{k} must be integer 0..100')
        for k in curves:
            if k in weather:
                v = weather[k]
                if isinstance(v, list):
                    self.vec(v, f'{where}.{k}', bounds=NONNEG)
                else:
                    self.num(v, f'{where}.{k}', NONNEG)
        for k in colors:
            if k in weather:
                v = weather[k]
                if isinstance(v, list) and len(v) == 3 and isinstance(v[0], list):
                    for i, rgb in enumerate(v):
                        self.vec(rgb, f'{where}.{k}[{i}]', bounds=NONNEG)
                else:
                    self.vec(v, f'{where}.{k}', bounds=NONNEG)

    def look(self, module):
        rel = 'looks/' + module + '.toml'
        d = self.read(rel)
        if not d:
            return
        self.n_looks += 1
        self.table(d, rel, {*ROOT, 'texture', 'fog_color', 'fog_colour', 'env_origin', 'fog_grid', 'weather', 'sky_haze'})
        self.nums(d, rel, ROOT)
        for k in ('fog_color', 'fog_colour', 'env_origin'):
            if k in d:
                self.vec(d[k], f'{rel}.{k}', bounds=ANY if k == 'env_origin' else UNIT)
        for near, far in [('fog_near','fog_far'), ('sky_fog_start','sky_fog_end'), ('parallax_fade_near','parallax_fade_far')]:
            if all(type(d.get(k)) in (int,float) for k in (near,far)):
                self.verify(d[near] < d[far], f'{rel}: {near} must precede {far}')
        if 'fog_grid' in d:
            grid = self.table(d['fog_grid'], rel + '.fog_grid', {*FOG, 'replace_cones'})
            self.nums(grid, rel + '.fog_grid', FOG)
            self.verify(type(grid.get('replace_cones', False)) is bool, rel + ': replace_cones should be boolean')
        if 'weather' in d:
            self.weather(d['weather'], rel + '.weather')
        if 'sky_haze' in d:
            self.nums(self.table(d['sky_haze'], rel + '.sky_haze', HAZE), rel + '.sky_haze', HAZE)
        if self.variant == 'full':
            for key in ('fog_grid', 'weather'):
                self.verify(key in d, f'{rel}: missing [{key}] in full pack')
        tex = d.get('texture', {})
        if not self.verify(isinstance(tex, dict), f'{rel}: texture must be a table'):
            return
        seen = set()
        for name, cfg in tex.items():
            where = f'{rel} [texture.{name}]'
            cfg = self.table(cfg, where, MAT)
            self.nums(cfg, where, MAT)
            self.verify(RES.fullmatch(name), f'{where}: invalid texture name')
            self.verify(name.lower() not in seen, f'{where}: case-insensitive duplicate texture')
            seen.add(name.lower())
            have = self.maps.get(name.lower(), set())
            self.verify(have, f'{where}: missing companion TGA')
            needed = set()
            for k in cfg.keys() & MAT.keys():
                if cfg[k] == 0:
                    continue
                needed.add('e' if k == 'emissive_strength' else 'h' if k.startswith(('parallax_', 'height_')) else 'rm')
            for missing in sorted(needed - have):
                self.error(f'{where}: tuning has no override/{name}_{missing}.tga')
        self.n_tex += len(seen)
        if self.variant == 'full' and not (seen or d.keys() & MAT.keys()):
            self.warnings.append(f'{rel}: no material tuning at root or [texture.*]')

    def run(self):
        self.index()
        mid, ver = self.manifest()
        self.kinds()
        self.overrides()
        for module in MODULES:
            self.look(module)
        for message in self.warnings:
            print('WARN', message, file=sys.stderr)
        for message in self.errors:
            print('ERROR', message, file=sys.stderr)
        suffixes = collections.Counter(k for ss in self.maps.values() for k in ss)
        print(f'{"FAIL" if self.errors else "OK"} {self.path} {mid} {ver} | '
              f'{self.n_looks} looks, {self.n_kinds} lamp kinds, {self.n_tex} texture sections, '
              f'{len(self.maps)} texture families, {sum(suffixes.values())} TGA {dict(sorted(suffixes.items()))}, '
              f'{self.n_txi} TXI, {len(self.errors)} errors, {len(self.warnings)} warnings')
        return int(bool(self.errors))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('directory', type=Path)
    parser.add_argument('--variant', choices=('full', 'lite', 'auto'), default='auto')
    args = parser.parse_args()
    if not args.directory.is_dir():
        parser.error('expected an unpacked mod directory')
    try:
        sys.exit(Check(args.directory, args.variant).run())
    except (OSError, UnicodeError) as exc:
        parser.error(str(exc))
