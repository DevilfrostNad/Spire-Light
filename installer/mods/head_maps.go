package mods

import "math"

func addHeadMaps(root, head, manifest string, mask, normals []byte) (Entry, error) {
	files := make(map[string][]byte, 10)
	for _, stage := range []string{"", "d1", "d2", "d3", "d"} {
		base := head + stage
		files[base+"_slp.tga"] = mask
		files[base+"_n.tga"] = normals
	}
	return importLocalFiles(root, []byte(manifest), "Override", files)
}

// Both maps are authored in the stock 256-unit UV space, bottom row first.
type headUV struct{ x, y float64 }

func headFade(t float64) float64 {
	t = min(1.0, max(0.0, t))
	return t * t * (3 - 2*t)
}

func (p headUV) box(a, b, c, d, w float64) float64 {
	return headFade(min(p.x-a, p.y-b, c-p.x, d-p.y) / w)
}

func (p headUV) oval(x, y, rx, ry, w float64) float64 {
	return headFade((1 - math.Hypot((p.x-x)/rx, (p.y-y)/ry)) / w)
}

func headMask(hair func(x, y float64) float64) []byte {
	const n = 256
	data := make([]byte, 18+3*n*n)
	data[2], data[13], data[15], data[16] = 2, 1, 1, 24
	for row := range n {
		for col := range n {
			x, y := float64(col)+.5, float64(row)+.5
			blue := byte(math.RoundToEven(216 * hair(x, y)))
			i := 18 + 3*(row*n+col)
			data[i], data[i+2] = blue, 255-blue
		}
	}
	return data
}

func headNormals(relief func(p headUV, u, v float64) (float64, float64)) []byte {
	const n = 512
	data := make([]byte, 18+3*n*n)
	data[2], data[13], data[15], data[16] = 2, 2, 2, 24
	pack := func(v float64) byte { return byte(math.RoundToEven((1 + v) * 127.5)) }
	for row := range n {
		for col := range n {
			x, y := (float64(col)+.5)/2, (float64(row)+.5)/2
			u, v := materialNoise(uint32(col), uint32(row)), materialNoise(uint32(row), uint32(col))
			nx, ny := relief(headUV{x, y}, u, v)
			z := 1 / math.Sqrt(1+nx*nx+ny*ny)
			i := 18 + 3*(row*n+col)
			data[i], data[i+1], data[i+2] = pack(z), pack(ny*z), pack(nx*z)
		}
	}
	return data
}
