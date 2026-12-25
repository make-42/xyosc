// Package batch draws many anti-aliased lines and rectangles with few draw
// calls. It produces the same geometry as vector.StrokeLine and
// vector.DrawFilledRect without building a path for every shape.
package batch

import (
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
)

// The most quads that uint16 indices can address.
const maxQuads = (math.MaxUint16 + 1) / 4

var (
	vertices []ebiten.Vertex
	indices  []uint16
	white    *ebiten.Image
)

// Line queues a line with butt caps. Call Flush to draw it.
func Line(dst *ebiten.Image, x0, y0, x1, y1, width float32, clr color.RGBA) {
	dx, dy := x1-x0, y1-y0
	length := float32(math.Sqrt(float64(dx*dx + dy*dy)))
	if length == 0 {
		return
	}
	nx, ny := -dy/length*width/2, dx/length*width/2
	quad(dst, [4][2]float32{{x0 + nx, y0 + ny}, {x1 + nx, y1 + ny}, {x1 - nx, y1 - ny}, {x0 - nx, y0 - ny}}, clr)
}

// Rect queues a filled rectangle. Call Flush to draw it.
func Rect(dst *ebiten.Image, x, y, width, height float32, clr color.RGBA) {
	quad(dst, [4][2]float32{{x, y}, {x, y + height}, {x + width, y + height}, {x + width, y}}, clr)
}

func quad(dst *ebiten.Image, corners [4][2]float32, clr color.RGBA) {
	if len(vertices) == 4*maxQuads {
		Flush(dst)
	}
	r, g, b, a := float32(clr.R)/0xff, float32(clr.G)/0xff, float32(clr.B)/0xff, float32(clr.A)/0xff
	base := uint16(len(vertices))
	for _, c := range corners {
		vertices = append(vertices, ebiten.Vertex{DstX: c[0], DstY: c[1], SrcX: 1, SrcY: 1, ColorR: r, ColorG: g, ColorB: b, ColorA: a})
	}
	indices = append(indices, base, base+1, base+2, base, base+2, base+3)
}

// Flush draws the queued shapes onto dst in the order they were queued. It has
// to be called before drawing anything else that should appear on top of them.
func Flush(dst *ebiten.Image) {
	if len(vertices) == 0 {
		return
	}
	if white == nil {
		img := ebiten.NewImage(3, 3)
		img.Fill(color.White)
		white = img.SubImage(image.Rect(1, 1, 2, 2)).(*ebiten.Image)
	}
	dst.DrawTriangles(vertices, indices, white, &ebiten.DrawTrianglesOptions{
		ColorScaleMode: ebiten.ColorScaleModePremultipliedAlpha,
		AntiAlias:      true,
	})
	vertices, indices = vertices[:0], indices[:0]
}
