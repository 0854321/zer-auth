// Command icon generates ZerAuth's monochrome key icon without external tools.
package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

func main() {
	const size = 1024
	im := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			px, py := float64(x)/size, float64(y)/size
			if rounded(px, py, .035, .035, .965, .965, .22) {
				im.SetNRGBA(x, y, color.NRGBA{24, 24, 27, 255})
			}
			radius := math.Hypot(px-.40, py-.38)
			if (radius < .15 && radius > .092) || segment(px, py, .50, .49, .73, .72) < .029 || segment(px, py, .65, .64, .71, .58) < .029 || segment(px, py, .72, .71, .78, .65) < .029 {
				im.SetNRGBA(x, y, color.NRGBA{250, 250, 250, 255})
			}
		}
	}
	if err := os.MkdirAll("assets", 0755); err != nil {
		panic(err)
	}
	f, err := os.Create("assets/icon.png")
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, im); err != nil {
		panic(err)
	}
}
func rounded(x, y, left, top, right, bottom, r float64) bool {
	if x < left || x > right || y < top || y > bottom {
		return false
	}
	cx, cy := math.Max(left+r, math.Min(right-r, x)), math.Max(top+r, math.Min(bottom-r, y))
	return math.Hypot(x-cx, y-cy) <= r
}
func segment(x, y, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	t := math.Max(0, math.Min(1, ((x-ax)*dx+(y-ay)*dy)/(dx*dx+dy*dy)))
	return math.Hypot(x-ax-t*dx, y-ay-t*dy)
}
