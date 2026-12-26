package main

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"xyosc/batch"
	"xyosc/config"
	"xyosc/fastsqrt"
)

// beam draws the XY trace like the spot of an oscilloscope tube: the faster it
// moves the fainter the line, and the longer ago it passed the more it has faded.
type beam struct {
	first   uint32  // index of the oldest sample that is still visible
	age     float64 // brightness left of the next segment
	recover float64 // ratio between the brightness of consecutive samples
	logBase float64
}

// newBeam prepares the drawing of numSamples segments, the last one being the
// newest.
func newBeam(numSamples uint32) beam {
	b := beam{age: 1, recover: 1, logBase: math.Log(config.Config.Line.InvSqrtOpacityControl.LogBase)}
	cfg := config.Config.Line.TimeDependentOpacityControl
	if !cfg.Enable || cfg.Base <= 0 || cfg.Base >= 1 {
		return b
	}
	// Segments older than this would have an alpha below 1/255.
	visible := math.Ceil(math.Log(1/math.Max(float64(config.ThirdColorAdj.A), 1)) / math.Log(cfg.Base))
	if visible < float64(numSamples) {
		b.first = numSamples - uint32(visible)
	}
	b.age = math.Pow(cfg.Base, float64(numSamples-b.first-1))
	b.recover = 1 / cfg.Base
	return b
}

// segment queues the segment of sample i. It has to be called for every index
// from b.first on, in order.
func (b *beam) segment(dst *ebiten.Image, i uint32, x0, y0, x1, y1 float32) {
	age := b.age
	b.age *= b.recover

	speed := 1.0
	cfg := config.Config.Line.InvSqrtOpacityControl
	if cfg.Enable {
		dx, dy := x1-x0, y1-y0
		strength := min(cfg.LinSens*max(float64(fastsqrt.FastInvSqrt32(dx*dx+dy*dy)), cfg.LinCutoffFrac)-cfg.LinCutoffFrac, 1)
		if cfg.UseLogDecrement {
			speed = cfg.LogOffset + math.Log(strength)/b.logBase
		} else {
			speed = strength
		}
		// Written so that NaN ends up at the minimum as well.
		if !(speed > cfg.MinFactor) {
			speed = cfg.MinFactor
		}
		speed = min(speed, 1)
	}

	// Speed dims the segment once: through its width, a line thinner than a pixel
	// being fainter, or else through its colour.
	width, f := config.Config.Line.ThicknessXY, age
	if config.Config.Line.OpacityAlsoAffectsThickness {
		width *= float32(speed)
	} else {
		f *= speed
	}
	// The colour is premultiplied, so all four channels fade together.
	c := config.ThirdColorAdj
	faded := color.RGBA{uint8(float64(c.R) * f), uint8(float64(c.G) * f), uint8(float64(c.B) * f), uint8(float64(c.A) * f)}
	if faded.A == 0 {
		return
	}
	batch.Line(dst, x0, y0, x1, y1, width, faded)
}
