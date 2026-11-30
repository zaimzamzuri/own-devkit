// icon-gen draws OWN DevKit's icon (internal/ui/web/icon.svg, the Project OWN
// mark, with OWN DevKit's </> in the ring) as PNGs at the sizes Windows shows, for go-winres, or into any folder:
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

// The mark on the SVG's 32-unit grid: an open ring centred on the tile, and
// a wireframe globe leaving it towards the top-right corner.
var (
	tile  = rgba(0x16, 0x15, 0x0f)
	edge  = rgba(0x3a, 0x38, 0x2f)
	ring  = rgba(0xe2, 0x49, 0x2f)
	globe = rgba(0xf2, 0xef, 0xe7)
)

// The ring: radius 8 around the centre, 3.8 wide with round ends, open
// between these angles (degrees, y downwards: the top-right quarter).
const (
	ringR, ringHalf = 8.0, 1.9
	gapFrom, gapTo  = -87.0, -3.0
	// The globe: a circle (0.8 wide), its meridian (an ellipse) and three
	// parallels (0.5 wide).
	gx, gy, gr = 23.07, 8.93, 3.3
	globeHalf  = 0.4
	meshHalf   = 0.25
	meridianRX = 1.4
	parallelY  = 1.7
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
	if inRing(x, y) {
		c = ring
	}
	if inGlobe(x-gx, y-gy) || inCode(x, y) {
		c = globe
	}
	return c
}

// The code sign in the ring, OWN DevKit's own: </>, 1.1 wide with round ends.
var code = [][4]float64{
	{13.75, 14.05, 12.25, 16}, {12.25, 16, 13.75, 17.95}, // <
	{18.25, 14.05, 19.75, 16}, {19.75, 16, 18.25, 17.95}, // >
	{16.68, 13.6, 15.32, 18.4}, // /
}

func inCode(x, y float64) bool {
	for _, l := range code {
		if toSegment(x, y, l) <= 0.55 {
			return true
		}
	}
	return false
}

// toSegment is the distance from a point to a line segment.
func toSegment(x, y float64, l [4]float64) float64 {
	dx, dy := l[2]-l[0], l[3]-l[1]
	t := math.Max(0, math.Min(1, ((x-l[0])*dx+(y-l[1])*dy)/(dx*dx+dy*dy)))
	return math.Hypot(x-l[0]-t*dx, y-l[1]-t*dy)
}

func inRing(x, y float64) bool {
	a := math.Atan2(y-16, x-16) * 180 / math.Pi
	if a <= gapFrom || a >= gapTo {
		return math.Abs(math.Hypot(x-16, y-16)-ringR) <= ringHalf
	}
	for _, e := range []float64{gapFrom, gapTo} { // the round ends
		ex, ey := 16+ringR*math.Cos(e*math.Pi/180), 16+ringR*math.Sin(e*math.Pi/180)
		if math.Hypot(x-ex, y-ey) <= ringHalf {
			return true
		}
	}
	return false
}

// inGlobe takes a point relative to the globe's centre.
func inGlobe(x, y float64) bool {
	if math.Abs(math.Hypot(x, y)-gr) <= globeHalf {
		return true
	}
	// the meridian: distance to the ellipse, near enough for a thin line
	f := x*x/(meridianRX*meridianRX) + y*y/(gr*gr) - 1
	gxx, gyy := 2*x/(meridianRX*meridianRX), 2*y/(gr*gr)
	if g := math.Hypot(gxx, gyy); g > 0 && math.Abs(f/g) <= meshHalf {
		return true
	}
	// the equator and two parallels, each reaching the circle
	for _, py := range []float64{0, -parallelY, parallelY} {
		w := math.Sqrt(gr*gr - py*py)
		if math.Hypot(x-math.Max(-w, math.Min(x, w)), y-py) <= meshHalf {
			return true
		}
	}
	return false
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
