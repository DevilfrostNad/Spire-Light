package compare

import (
	"bytes"
	"crypto/sha256"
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
}

func readState(path string) (state, error) {
	var dump struct {
		Facts struct {
			Sim struct {
				Module, Hash string
				Tick         int
			}
			Play struct {
				Soles []float64 `json:"soles_m"`
				View  []float64
			}
			Pipelines struct{ Failed int }
		}
	}
	data, err := read(path, 32<<20)
	if err != nil {
		return state{}, err
	}
	if err := json.Unmarshal(data, &dump); err != nil {
		return state{}, errors.New("Повреждены данные кадра KJK.")
	}
	d := dump.Facts
	if !strings.EqualFold(d.Sim.Module, module) || d.Sim.Tick != 375 || strings.TrimSpace(d.Sim.Hash) == "" ||
		len(d.Play.Soles) != 3 || len(d.Play.View) != 3 || d.Pipelines.Failed != 0 {
		return state{}, errors.New("KJK не подтвердил отрисовку сцены «Эндар Спайр» в нужный момент.")
	}
	return state{d.Sim.Hash, [3]float64(d.Play.Soles), [3]float64(d.Play.View)}, nil
}

type shot struct {
	state     state
	png       []byte
	pixels    [sha256.Size]byte
	smoothed  bool
	detail    detail
	materials materials
}

func (s *shot) load(dir string) error {
	start, err := readState(filepath.Join(dir, "start.json"))
	if err != nil {
		return err
	}
	end, err := readState(filepath.Join(dir, "end.json"))
	if err != nil {
		return err
	}
	if start != end {
		return errors.New("Персонаж сдвинулся во время съёмки. Повторите сравнение.")
	}
	s.state = start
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
	h := sha256.New()
	varied := false
	baseline := frame.RGBAAt(400, 96)
	for y := 96; y < 624; y++ {
		row := frame.Pix[frame.PixOffset(400, y):frame.PixOffset(880, y)]
		h.Write(row)
		for x := 400; !varied && x < 880; x++ {
			varied = frame.RGBAAt(x, y) != baseline
		}
	}
	if !varied {
		return errors.New("Портрет не отрисован. Проверьте драйвер видеокарты.")
	}
	copy(s.pixels[:], h.Sum(nil))
	var out bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&out, frame); err != nil {
		return err
	}
	s.png = out.Bytes()
	return nil
}
