// Package bloom adds the halo that surrounds a bright trace on a phosphor
// screen. The frame is blurred at a half, a quarter and an eighth of its size,
// which gives a tight glow with a wide soft tail at little cost.
package bloom

import (
	_ "embed"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/ztrue/tracerr"

	"xyosc/utils"
)

//go:embed blur.kage.go
var blurCode []byte

// How much each level, from tight to wide, contributes to the halo.
var weights = [3]float32{0.6, 0.55, 0.45}

type level struct {
	image, scratch *ebiten.Image
}

var (
	shader *ebiten.Shader
	levels [len(weights)]level
	size   [2]int
)

func allocate(width, height int) {
	if shader == nil {
		var err error
		shader, err = ebiten.NewShader(blurCode)
		utils.CheckError(tracerr.Wrap(err))
	}
	size = [2]int{width, height}
	for i := range levels {
		for _, img := range []*ebiten.Image{levels[i].image, levels[i].scratch} {
			if img != nil {
				img.Deallocate()
			}
		}
		width, height = max(width/2, 1), max(height/2, 1)
		levels[i] = level{ebiten.NewImage(width, height), ebiten.NewImage(width, height)}
	}
}

// scaled draws src over the whole of dst with linear filtering.
func scaled(dst, src *ebiten.Image, op *ebiten.DrawImageOptions) {
	d, s := dst.Bounds().Size(), src.Bounds().Size()
	op.Filter = ebiten.FilterLinear
	op.GeoM.Scale(float64(d.X)/float64(s.X), float64(d.Y)/float64(s.Y))
	dst.DrawImage(src, op)
}

func blur(dst, src *ebiten.Image, x, y float32) {
	s := dst.Bounds().Size()
	op := &ebiten.DrawRectShaderOptions{Blend: ebiten.BlendCopy}
	op.Images[0] = src
	op.Uniforms = map[string]any{"Direction": []float32{x, y}}
	dst.DrawRectShader(s.X, s.Y, shader, op)
}

// Apply adds the halo of everything on screen that is brighter than background.
func Apply(screen *ebiten.Image, strength float32, background color.RGBA) {
	if strength <= 0 {
		return
	}
	s := screen.Bounds().Size()
	if size != [2]int{s.X, s.Y} {
		allocate(s.X, s.Y)
	}
	source := screen
	for i, l := range levels {
		scaled(l.image, source, &ebiten.DrawImageOptions{Blend: ebiten.BlendCopy})
		if i == 0 && background.A != 0 {
			// Only what stands out from the background may glow.
			subtract(l.image, background)
		}
		blur(l.scratch, l.image, 1, 0)
		blur(l.image, l.scratch, 0, 1)
		source = l.image
	}
	for i, l := range levels {
		op := &ebiten.DrawImageOptions{
			// Screen blending: it brightens towards white without overshooting.
			Blend: ebiten.Blend{
				BlendFactorSourceRGB:        ebiten.BlendFactorOneMinusDestinationColor,
				BlendFactorSourceAlpha:      ebiten.BlendFactorOneMinusDestinationAlpha,
				BlendFactorDestinationRGB:   ebiten.BlendFactorOne,
				BlendFactorDestinationAlpha: ebiten.BlendFactorOne,
				BlendOperationRGB:           ebiten.BlendOperationAdd,
				BlendOperationAlpha:         ebiten.BlendOperationAdd,
			},
		}
		w := weights[i] * strength
		op.ColorScale.Scale(w, w, w, w)
		scaled(screen, l.image, op)
	}
}

var white *ebiten.Image

// subtract removes the colour of the background from dst, leaving alpha alone.
func subtract(dst *ebiten.Image, background color.RGBA) {
	if white == nil {
		white = ebiten.NewImage(1, 1)
		white.Fill(color.White)
	}
	op := &ebiten.DrawImageOptions{
		Blend: ebiten.Blend{
			BlendFactorSourceRGB:        ebiten.BlendFactorOne,
			BlendFactorSourceAlpha:      ebiten.BlendFactorZero,
			BlendFactorDestinationRGB:   ebiten.BlendFactorOne,
			BlendFactorDestinationAlpha: ebiten.BlendFactorOne,
			BlendOperationRGB:           ebiten.BlendOperationReverseSubtract,
			BlendOperationAlpha:         ebiten.BlendOperationAdd,
		},
	}
	s := dst.Bounds().Size()
	op.GeoM.Scale(float64(s.X), float64(s.Y))
	op.ColorScale.ScaleWithColor(background)
	dst.DrawImage(white, op)
}
