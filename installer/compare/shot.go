package compare

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"path/filepath"
	"strings"
)

// play.soles_m anchors the portrait. The third-person camera in the dump
// is unrelated to the fixed portrait camera.
type state struct {
	hash        string
	soles, view [3]float64
	pose        [3]float64
}

type portraitFrame struct {
	state
	frame, lights int
}

// Calibration has a different camera. Check the same subject and pose in
// all three passes, and compare light counts only for the two fixed shots.
func readState(path, body string) (portraitFrame, error) {
	var dump struct {
		Frame int
		Facts struct {
			Scene struct{ Name string }
			RTWP  struct {
				Mode string
				Me   struct{ Rig string }
			}
			Lighting   struct{ Active *int }
			Characters struct {
				Roster []struct {
					ID               *int
					Who, Legs, Torso string
					Alive            bool
					Pitch            *float64 `json:"head_pitch"`
					Yaw              *float64 `json:"head_yaw"`
					Facing           *float64 `json:"legs_yaw"`
				}
			}
			Sim struct {
				Module, Hash string
				Tick         int
			}
			Play struct {
				Soles []*float64 `json:"soles_m"`
				View  []*float64
			}
			Pipelines struct{ Total, Waiting, Failed *int }
		}
	}
	data, err := read(path, 32<<20)
	if err != nil {
		return portraitFrame{}, err
	}
	if err := json.Unmarshal(data, &dump); err != nil {
		return portraitFrame{}, errors.New("Повреждены данные кадра KJK.")
	}
	d := dump.Facts
	if dump.Frame <= 0 || !strings.EqualFold(d.Sim.Module, module) || d.Sim.Tick != 375 ||
		len(d.Sim.Hash) != 64 || len(d.Play.Soles) != 3 || len(d.Play.View) != 3 ||
		d.Scene.Name != "play "+body+" in "+module || d.RTWP.Mode != "kjk.kotor.classic_rtwp" || d.RTWP.Me.Rig != "OdysseyNative" {
		return portraitFrame{}, errors.New("KJK не подтвердил сцену «Эндар Спайр» в нужный момент.")
	}
	if _, err := hex.DecodeString(d.Sim.Hash); err != nil {
		return portraitFrame{}, errors.New("Повреждён хеш состояния KJK.")
	}
	p := d.Pipelines
	if p.Total == nil || *p.Total <= 0 || p.Failed == nil || *p.Failed != 0 ||
		p.Waiting == nil || *p.Waiting != 0 || d.Lighting.Active == nil || *d.Lighting.Active <= 0 {
		return portraitFrame{}, errors.New("KJK не подтвердил готовность освещения и шейдеров. Повторите сравнение.")
	}
	result := portraitFrame{frame: dump.Frame, lights: *d.Lighting.Active}
	result.hash = d.Sim.Hash
	for i := range result.soles {
		if d.Play.Soles[i] == nil || d.Play.View[i] == nil {
			return portraitFrame{}, errors.New("Не удалось определить положение модели.")
		}
		result.soles[i], result.view[i] = *d.Play.Soles[i], *d.Play.View[i]
	}
	found := false
	for _, c := range d.Characters.Roster {
		if (c.ID == nil || *c.ID != 0) && c.Who != "player 0" {
			continue
		}
		if found || c.ID == nil || *c.ID != 0 || c.Who != "player 0" || !c.Alive ||
			c.Legs != "BOTH_STAND1" || c.Torso != "BOTH_STAND1" ||
			c.Pitch == nil || c.Yaw == nil || c.Facing == nil {
			return portraitFrame{}, errors.New("KJK не подтвердил позу модели.")
		}
		result.pose = [3]float64{*c.Pitch, *c.Yaw, *c.Facing}
		found = true
	}
	if !found {
		return portraitFrame{}, errors.New("Персонаж отсутствует в данных кадра.")
	}
	return result, nil
}

type shot struct {
	state     state
	lights    int
	png       []byte
	pixels    []byte
	smoothed  bool
	detail    detail
	materials materials
}

var portraitArea = image.Rect(400, 96, 880, 624)

// Count a pixel once if any colour channel differs by more than 8/255.
// The overlay uses the same decision, in row order, low bit first.
// A difference can also come from variation across identical captures.
func changedPixels(a, b []byte) (count int, mask []byte) {
	for i := 0; i < len(a); i += 4 {
		for c := i; c < i+3; c++ {
			if d := int(a[c]) - int(b[c]); d > 8 || d < -8 {
				if mask == nil {
					mask = make([]byte, (len(a)/4+7)/8)
				}
				pixel := i / 4
				mask[pixel/8] |= 1 << (pixel % 8)
				count++
				break
			}
		}
	}
	return count, mask
}

func (s *shot) load(dir, body string) error {
	start, err := readState(filepath.Join(dir, "start.json"), body)
	if err != nil {
		return err
	}
	end, err := readState(filepath.Join(dir, "end.json"), body)
	if err != nil {
		return err
	}
	if end.frame <= start.frame || start.state != end.state || start.lights != end.lights {
		return errors.New("Не удалось подтвердить неподвижную позу и освещение во время съёмки. Повторите сравнение.")
	}
	s.state, s.lights = start.state, start.lights
	data, err := read(filepath.Join(dir, "portrait.png"), 16<<20)
	if err != nil {
		return err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 1280 || cfg.Height != 720 {
		return errors.New("KJK не вернул PNG 1280 × 720.")
	}
	b := bytes.NewReader(data)
	img, err := png.Decode(b)
	if err != nil || b.Len() != 0 {
		return errors.New("Повреждён PNG из KJK.")
	}
	// Compare decoded pixels in the portrait, not PNG metadata or the HUD.
	// Re-encode so no metadata, game paths, or unknown chunks enter the HTML.
	frame := image.NewRGBA(img.Bounds())
	draw.Draw(frame, frame.Bounds(), img, image.Point{}, draw.Src)
	area := portraitArea
	s.pixels = make([]byte, 0, area.Dx()*area.Dy()*4)
	varied := false
	baseline := frame.RGBAAt(area.Min.X, area.Min.Y)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		row := frame.Pix[frame.PixOffset(area.Min.X, y):frame.PixOffset(area.Max.X, y)]
		s.pixels = append(s.pixels, row...)
		for x := area.Min.X; !varied && x < area.Max.X; x++ {
			varied = frame.RGBAAt(x, y) != baseline
		}
	}
	if !varied {
		return errors.New("Портрет не отрисован. Проверьте драйвер видеокарты.")
	}
	var out bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&out, frame); err != nil {
		return err
	}
	s.png = out.Bytes()
	return nil
}
