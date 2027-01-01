package mods

// Sample the original 512-unit UV layout at the centres of 256x256 texels.
// TGA stores BGR, bottom row first. Blue leaves the cavity channel fully open.
func stockMaterialMap(pixel func(x, y float64) (byte, byte)) []byte {
	const n = 256
	data := make([]byte, 18+3*n*n)
	data[2], data[13], data[15], data[16] = 2, 1, 1, 24
	for row := 0; row < n; row++ {
		for col := 0; col < n; col++ {
			roughness, metalness := pixel(float64(2*col+1), float64(2*row+1))
			i := 18 + (row*n+col)*3
			data[i], data[i+1], data[i+2] = 255, metalness, roughness
		}
	}
	return data
}
