package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

func main() {
	img := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	pts := [][2]float64{{14, 68}, {34, 68}, {50, 25}, {74, 102}, {92, 68}, {114, 68}}
	for i := 0; i < 128; i++ {
		for j := 0; j < 128; j++ {
			x, y := float64(i), float64(j)
			if math.Hypot(math.Max(0, math.Abs(x-63.5)-32), math.Max(0, math.Abs(y-63.5)-32)) > 31 {
				continue
			}
			c := color.NRGBA{18, 49, 53, 255}
			for k := 1; k < len(pts); k++ {
				a, b := pts[k-1], pts[k]
				u, v := b[0]-a[0], b[1]-a[1]
				t := math.Max(0, math.Min(1, ((x-a[0])*u+(y-a[1])*v)/(u*u+v*v)))
				if math.Hypot(x-a[0]-t*u, y-a[1]-t*v) < 5 {
					c = color.NRGBA{85, 227, 195, 255}
				}
			}
			img.SetNRGBA(i, j, c)
		}
	}
	f, _ := os.Create("assets/icon.png")
	defer f.Close()
	png.Encode(f, img)
}
