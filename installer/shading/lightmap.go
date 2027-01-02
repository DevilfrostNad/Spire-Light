// Package shading prepares a private KJK folder with just the selected
// lighting, water and transparency shaders. KJK uses its embedded code for all other shaders.
package shading

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
)

const fileName = "odyssey_lightmap.wesl"

//go:embed odyssey_lightmap.wesl
var source []byte

const ambientName = "odyssey_ambient.wesl"

//go:embed odyssey_ambient.wesl
var ambient []byte

// Part of apply_dark_room_lift, embedded separately to leave the previously
// tested room and metal shader bytes unchanged for existing installations.
//
//go:embed room.inc.wesl
var room []byte

//go:embed midtones.inc.wesl
var midtones []byte

//go:embed face.inc.wesl
var face []byte

//go:embed hair.inc.wesl
var hair []byte

//go:embed mask.inc.wesl
var mask []byte

const waterName = "odyssey_water.wesl"

//go:embed odyssey_water.wesl
var water []byte

const layersName = "legacy_blend.wesl"

//go:embed legacy_blend.wesl
var layers []byte

const rolloffName = "rolloff.wesl"

// KJK 5a13aa7 with local shadow detail before AgX. See rolloff.LICENSE.txt.
//
//go:embed rolloff.wesl
var rolloff []byte

type Guards struct{ Lightmap, Room, Contrast, Midtones, Metal, Face, Hair, Masked, Water, Whitecaps, FullDepth, Layers, Flashes, ShadowDetail bool }

// Compile one ambient shader for the requested combination. Only built-in
// constants and fragments vary. No text from the player profile enters the source.
func (g Guards) ambientSource() []byte {
	body := ambient
	var fragment []byte
	if !g.Room {
		body = bytes.Replace(body, []byte("const SPIRE_ROOM_GUARD: bool = true;"), []byte("const SPIRE_ROOM_GUARD: bool = false;"), 1)
	}
	if g.Metal {
		body = bytes.Replace(body, []byte("const SPIRE_METAL_FILL: bool = false;"), []byte("const SPIRE_METAL_FILL: bool = true;"), 1)
	}
	if g.Face || g.Hair {
		body = bytes.Replace(body, []byte("PROBED, UNLIT,"), []byte("PROBED, HAS_PBR_RM, PBR_BIT, UNLIT,"), 1)
		if g.Face && g.Masked {
			body = bytes.Replace(body, []byte("import kjk::odyssey_helpers"), []byte("import kjk::odyssey_brdf::{spire_weights};\nimport kjk::odyssey_helpers"), 1)
			fragment = append(fragment, mask...)
		}
		if g.Hair {
			fragment = append(fragment, hair...)
		}
		if g.Face {
			anchor := []byte("    let eyes = ")
			fragment = bytes.Replace(face, anchor, append(fragment, anchor...), 1)
		}
	}
	if g.Room && g.Contrast {
		body = bytes.Replace(body, []byte("LUMA, ROOM,"), []byte("LUMA, ROOM, HAS_LIGHTMAP, OPAQUE_SURFACE, LAMP_TEXELS, PUNCH_THROUGH,"), 1)
		lighting := room
		if g.Midtones {
			lighting = midtones
		}
		fragment = append(fragment, lighting...)
	}
	if len(fragment) != 0 {
		at := []byte("    let regular = dark_w * weight;\n")
		body = bytes.Replace(body, at, append(at, fragment...), 1)
	}
	return body
}

type shader struct {
	name string
	body []byte
}

// Attach is called on the final player command after stripping inherited
// KJK_* variables. A regular session can restart after the launcher exits,
// so reuse a versioned folder under User. Benchmarks and comparisons use
// their own scratch directories. Never adopt extra files or overwrite edits.
func (g Guards) Attach(cmd *exec.Cmd, base string, linked func(os.FileInfo) bool) error {
	var wanted []shader
	if g.Lightmap {
		wanted = append(wanted, shader{fileName, source})
	}
	if g.Room || g.Metal || g.Face || g.Hair {
		wanted = append(wanted, shader{ambientName, g.ambientSource()})
	}
	if g.Water || g.Whitecaps {
		body, err := g.waterSource()
		if err != nil {
			return err
		}
		wanted = append(wanted, shader{waterName, body})
	}
	if g.Layers {
		// The native guard performs the full clears required by this shader.
		// Never install the strict pass for a merged or unguarded command.
		env := cmd.Environ()
		if cmd.Env == nil || !slices.Contains(env, "KJK_LEGACY_BLEND_MERGE=0") || !slices.Contains(env, "KJK_SPIRE_LAYER_GUARD=on") {
			return errors.New("Защита прозрачных слоёв требует раздельной отрисовки и поддержки движка.")
		}
		wanted = append(wanted, shader{layersName, layers})
	}
	if g.Flashes {
		body, err := flashSource()
		if err != nil {
			return err
		}
		wanted = append(wanted, shader{lightingName, body})
	}
	if g.ShadowDetail {
		wanted = append(wanted, shader{rolloffName, rolloff})
	}
	if len(wanted) == 0 {
		return nil
	}
	if st, err := os.Lstat(base); err != nil || !st.IsDir() || linked(st) || !filepath.IsAbs(base) {
		return errors.New("Недоступна папка шейдеров Spire Light.")
	}
	h := sha256.New()
	for _, s := range wanted {
		h.Write([]byte(s.name))
		sum := sha256.Sum256(s.body)
		h.Write(sum[:])
	}
	dir := filepath.Join(base, fmt.Sprintf("Spire-Lighting-%x", h.Sum(nil)[:10]))
	if err := os.Mkdir(dir, 0700); err == nil {
		for _, s := range wanted {
			file, err := os.OpenFile(filepath.Join(dir, s.name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			_, err = file.Write(s.body)
			if err = errors.Join(err, file.Close()); err != nil {
				return err
			}
		}
	} else if !os.IsExist(err) {
		return err
	}
	if !matches(dir, wanted, linked) {
		return fmt.Errorf("Папка шейдера изменена. Отключите фильтры света, воды и защиту прозрачных слоёв или проверьте содержимое %s.", dir)
	}
	cmd.Env = append(cmd.Env, "KJK_SHADER_DIR="+dir)
	// Multisampled views can lose depth when the GPU load drops. Only
	// request it for guarded refraction. Whitecaps alone need no depth pass.
	if g.Water && g.FullDepth {
		cmd.Env = append(cmd.Env, "KJK_DEPTH_PREPASS=full")
	}
	return nil
}

func matches(dir string, wanted []shader, linked func(os.FileInfo) bool) bool {
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || linked(st) {
		return false
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != len(wanted) {
		return false
	}
	for _, s := range wanted {
		if !matchesSource(filepath.Join(dir, s.name), s.body, linked) {
			return false
		}
	}
	return true
}

func matchesSource(path string, source []byte, linked func(os.FileInfo) bool) bool {
	before, err := os.Lstat(path)
	if err != nil || !before.Mode().IsRegular() || linked(before) || before.Size() != int64(len(source)) {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(before, opened) {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(len(source))+1))
	return err == nil && bytes.Equal(data, source)
}
