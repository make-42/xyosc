// Package batch draws many anti-aliased lines and rectangles with few draw
// calls. Line edges are smoothed by a shader that computes how much of each pixel
// the line covers, which needs no supersampled buffer. Rectangles are
// supersampled by ebiten instead: neighbours narrower than a pixel then add up to
// a solid area, where blending their separate coverages would leave it faint.
package batch

import (
	_ "embed"
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/ztrue/tracerr"

	"xyosc/utils"
)

//go:embed coverage.kage.go
var coverageCode []byte

// The most quads that uint16 indices can address.
const maxQuads = (math.MaxUint16 + 1) / 4

var (
	vertices []ebiten.Vertex
	indices  []uint16
	shader   *ebiten.Shader
	white    *ebiten.Image
	// Whether the queued quads are rectangles rather than lines.
	rects bool
)

// Line queues a line with butt caps. Call Flush to draw it.
func Line(dst *ebiten.Image, x0, y0, x1, y1, width float32, clr color.RGBA) {
	dx, dy := x1-x0, y1-y0
	length := float32(math.Sqrt(float64(dx*dx + dy*dy)))
	if length == 0 {
		return
	}
	setKind(dst, false)
	// One extra pixel on each side leaves room for the partially covered ones.
	quad(dst, (x0+x1)/2, (y0+y1)/2, dx/length, dy/length, length/2, abs(width)/2, 1, clr)
}

// Rect queues a filled rectangle. Call Flush to draw it.
func Rect(dst *ebiten.Image, x, y, width, height float32, clr color.RGBA) {
	setKind(dst, true)
	quad(dst, x+width/2, y+height/2, 1, 0, width/2, height/2, 0, clr)
}

func abs(v float32) float32 {
	return max(v, -v)
}

// setKind flushes the queue if it holds the other kind of shape.
func setKind(dst *ebiten.Image, rect bool) {
	if rects != rect {
		Flush(dst)
		rects = rect
	}
}

// quad queues the rectangle centred on (cx, cy) that extends halfLength along
// the unit vector (ux, uy) and halfWidth across it, grown by margin.
func quad(dst *ebiten.Image, cx, cy, ux, uy, halfLength, halfWidth, margin float32, clr color.RGBA) {
	if len(vertices) == 4*maxQuads {
		Flush(dst)
	}
	r, g, b, a := float32(clr.R)/0xff, float32(clr.G)/0xff, float32(clr.B)/0xff, float32(clr.A)/0xff
	along, across := halfLength+margin, halfWidth+margin
	base := uint16(len(vertices))
	for _, corner := range [4][2]float32{{-along, -across}, {along, -across}, {along, across}, {-along, across}} {
		s, t := corner[0], corner[1]
		vertices = append(vertices, ebiten.Vertex{
			DstX: cx + ux*s - uy*t, DstY: cy + uy*s + ux*t, SrcX: 1, SrcY: 1,
			ColorR: r, ColorG: g, ColorB: b, ColorA: a,
			Custom0: s, Custom1: t, Custom2: halfLength, Custom3: halfWidth,
		})
	}
	indices = append(indices, base, base+1, base+2, base, base+2, base+3)
}

// Flush draws the queued shapes onto dst in the order they were queued. It has
// to be called before drawing anything else that should appear on top of them.
func Flush(dst *ebiten.Image) {
	if len(vertices) == 0 {
		return
	}
	if rects {
		if white == nil {
			img := ebiten.NewImage(3, 3)
			img.Fill(color.White)
			white = img.SubImage(image.Rect(1, 1, 2, 2)).(*ebiten.Image)
		}
		dst.DrawTriangles(vertices, indices, white, &ebiten.DrawTrianglesOptions{
			ColorScaleMode: ebiten.ColorScaleModePremultipliedAlpha,
			AntiAlias:      true,
		})
	} else {
		drawLines(dst)
	}
	vertices, indices = vertices[:0], indices[:0]
}

func drawLines(dst *ebiten.Image) {
	if shader == nil {
		var err error
		shader, err = ebiten.NewShader(coverageCode)
		utils.CheckError(tracerr.Wrap(err))
	}
	dst.DrawTrianglesShader(vertices, indices, shader, nil)
}
