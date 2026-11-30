// icon-gen draws OWN DevKit's icon (internal/ui/web/icon.svg, the Project OWN
// mark) as PNGs at the sizes Windows shows, for go-winres:
//
//	go run ./tools/icon-gen winres
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

// The mark on the SVG's 32-unit grid.
var (
	tile   = rgba(0x16, 0x15, 0x0f)
	edge   = rgba(0x3a, 0x38, 0x2f)
	ring   = rgba(0xe2, 0x49, 0x2f)
	needle = rgba(0xf2, 0xef, 0xe7)
)

func rgba(r, g, b uint8) [4]float64 {
	return [4]float64{float64(r) / 255, float64(g) / 255, float64(b) / 255, 1}
}

// at is the mark's colour at a point on the 32-unit grid.
func at(x, y float64) [4]float64 {
	var c [4]float64
	// The tile: a 30-unit square with 8-unit corners, a 1-unit edge.
	qx, qy := math.Abs(x-16)-7, math.Abs(y-16)-7
	d := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - 8
	switch {
	case math.Abs(d) <= 0.5:
		c = edge
	case d < 0:
		c = tile
	}
	// The ring: radius 8, 3.6 wide.
	if math.Abs(math.Hypot(x-16, y-16)-8) <= 1.8 {
		c = ring
	}
	// The needle, above and below: 3.4 wide with round ends.
	if segment(x, y, 3.6, 9.2) <= 1.7 || segment(x, y, 22.8, 28.4) <= 1.7 {
		c = needle
	}
	return c
}

// segment is the distance from a point to the vertical line x=16, y0..y1.
func segment(x, y, y0, y1 float64) float64 {
	return math.Hypot(x-16, y-math.Max(y0, math.Min(y, y1)))
}

func draw(size int) *image.NRGBA {
	const n = 16 // samples per pixel, each way
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	scale := 32 / float64(size)
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var r, g, b, a float64
			for sy := 0; sy < n; sy++ {
				for sx := 0; sx < n; sx++ {
					c := at((float64(px)+(float64(sx)+0.5)/n)*scale, (float64(py)+(float64(sy)+0.5)/n)*scale)
					r, g, b, a = r+c[0]*c[3], g+c[1]*c[3], b+c[2]*c[3], a+c[3]
				}
			}
			if a == 0 {
				continue
			}
			img.SetNRGBA(px, py, color.NRGBA{
				R: uint8(math.Round(r / a * 255)), G: uint8(math.Round(g / a * 255)),
				B: uint8(math.Round(b / a * 255)), A: uint8(math.Round(a / (n * n) * 255)),
			})
		}
	}
	return img
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: icon-gen DIR")
		os.Exit(2)
	}
	for _, s := range []struct {
		size int
		name string
	}{{256, "icon.png"}, {48, "icon48.png"}, {32, "icon32.png"}, {16, "icon16.png"}} {
		f, err := os.Create(filepath.Join(os.Args[1], s.name))
		if err == nil {
			err = png.Encode(f, draw(s.size))
			if cerr := f.Close(); err == nil {
				err = cerr
			}
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}
