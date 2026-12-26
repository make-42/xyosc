// Package persistence keeps the afterimage of earlier frames. A pixel shows the
// brighter of what was just drawn and what is left of its history, and the
// history fades by elapsed time, so the result does not depend on the frame rate.
package persistence

import (
	_ "embed"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/ztrue/tracerr"

	"xyosc/utils"
)

//go:embed decay.kage.go
var decayCode []byte

var (
	shader        *ebiten.Shader
	history, next *ebiten.Image
	frame         int
)

// Init (re)creates the history buffers.
func Init(width, height int) {
	if shader == nil {
		var err error
		shader, err = ebiten.NewShader(decayCode)
		utils.CheckError(tracerr.Wrap(err))
	}
	if history != nil {
		history.Deallocate()
		next.Deallocate()
	}
	history = ebiten.NewImage(width, height)
	next = ebiten.NewImage(width, height)
}

// Accumulate fades the history, adds the frame and returns the result. decay is
// the fraction of brightness that a faint pixel keeps over the time since the
// previous call. A knee above 0 makes bright pixels fade faster than that, like
// a phosphor that flashes and then lingers.
func Accumulate(current *ebiten.Image, decay, knee float64) *ebiten.Image {
	// Shifting the dither pattern every frame keeps it from being visible.
	frame = (frame + 1) % 64
	size := history.Bounds().Size()
	op := &ebiten.DrawRectShaderOptions{Blend: ebiten.BlendCopy}
	op.Images[0] = history
	op.Images[1] = current
	op.Uniforms = map[string]any{"Decay": float32(decay), "Knee": float32(max(knee, 0)), "Seed": float32(frame)}
	next.DrawRectShader(size.X, size.Y, shader, op)
	history, next = next, history
	return history
}
