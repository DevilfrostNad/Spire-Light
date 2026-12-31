// Command shorecheck compares fixed Lehon or Manaan sequences.
// Only aggregate measurements are written to stdout.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
)

func load(path string) (image.Image, error) {
	const limit = 32 << 20
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(io.LimitReader(f, limit))
	if err != nil {
		return nil, err
	}
	if !(cfg.Width == 1280 && cfg.Height == 720 || cfg.Width == 1920 && cfg.Height == 1080) {
		return nil, fmt.Errorf("expected 1280x720 or 1920x1080, got %dx%d", cfg.Width, cfg.Height)
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	return png.Decode(io.LimitReader(f, limit))
}

// Reproject one pixel centre from the 135 degree reference camera.
// A pure turn about the same eye needs no estimate of the depth of the sand.
func project(x, y, yaw, width int) image.Point {
	const rad = math.Pi / 180
	s, c := math.Sincos(32 * rad)
	sn, cs := math.Sincos(float64(135-yaw) * rad)
	f := 360 / math.Tan(37.5*rad)
	a := (float64(x) + 0.5 - 640) / f
	h := (float64(y) + 0.5 - 360) / f
	down, front := s+c*h, c-s*h
	forward := cs*front + sn*a
	z := c*forward + s*down
	scale := float64(width) / 1280
	return image.Pt(int(scale*(640+f*(cs*a-sn*front)/z)), int(scale*(360+f*(c*down-s*forward)/z)))
}

func jump(img image.Image, yaw int) float64 {
	var sums [2]float64
	for x := 616; x < 802; x++ {
		y := int(math.RoundToEven(763 - 0.521*float64(x)))
		for i, offset := range []int{4, 7} {
			p := project(x, y+offset, yaw, img.Bounds().Dx())
			r, g, b, _ := img.At(p.X, p.Y).RGBA()
			sums[i] += (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 257
		}
	}
	return (sums[1] - sums[0]) / 186
}

func compare(out io.Writer, ref, guard string) error {
	if ref == "" || guard == "" {
		return fmt.Errorf("provide both -ref and -guard folders")
	}
	width := 0
	var rows []string
	for yaw := 135; yaw >= 125; yaw-- {
		name := fmt.Sprintf("step%d.png", yaw)
		if yaw == 135 {
			name = "sand.png"
		}
		a, err := load(filepath.Join(ref, name))
		if err != nil {
			return err
		}
		b, err := load(filepath.Join(guard, name))
		if err != nil {
			return err
		}
		if width == 0 {
			width = a.Bounds().Dx()
		}
		if a.Bounds() != b.Bounds() || a.Bounds().Dx() != width {
			return fmt.Errorf("resolution changed at %s", name)
		}
		rows = append(rows, fmt.Sprintf("%d,%d,%.2f,%.2f", width, yaw, jump(a, yaw), jump(b, yaw)))
	}
	fmt.Fprintln(out, "width,yaw,baseline,guard")
	for _, line := range rows {
		if _, err := fmt.Fprintln(out, line); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	ref := flag.String("ref", "", "folder with the original shader captures")
	guard := flag.String("guard", "", "folder with the guarded shader captures")
	bay := flag.Bool("bay", false, "measure the Manaan refraction seam in a.png, b.png and c.png")
	flag.Parse()
	run := compare
	if *bay {
		run = compareBay
	}
	if err := run(os.Stdout, *ref, *guard); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
