// Package metronome draws beat indicators.
package metronome

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	beatsAhead   = 2    // how many beats are on their way in at once
	flashSeconds = 0.09 // time constant of the flash on the beat
	markWidth    = 6.0
)

// Approach draws marks that travel from both edges at a steady speed and meet
// in the middle on the beat, so that it can be seen coming. The meeting point
// flashes on the beat.
type Approach struct {
	Width, Y, Height float32
	// FlashWidth is how wide the flash starts.
	FlashWidth float32
	Color      color.RGBA // premultiplied
}

// Draw renders the indicator. beats counts beats from any beat, period is the
// length of one in seconds, and confidence in [0, 1] dims an unsure reading.
func (a Approach) Draw(screen *ebiten.Image, beats, period, confidence float64) {
	_, phase := math.Modf(beats)
	if phase < 0 {
		phase++
	}
	// Below 0.15 the tempo is usually wrong, above 0.5 it is usually right.
	strength := 0.4 + 0.6*max(0, min(1, (confidence-0.15)/0.35))
	centre := a.Width / 2
	rect := func(x, y, width, height float32, opacity float64) {
		c := a.Color
		scale := opacity * strength
		c.R, c.G, c.B, c.A = uint8(float64(c.R)*scale), uint8(float64(c.G)*scale), uint8(float64(c.B)*scale), uint8(float64(c.A)*scale)
		vector.DrawFilledRect(screen, x, y, width, height, c, true)
	}

	// The target, a little taller than the track so it stays visible.
	rect(centre-1, a.Y-a.Height/2, 2, a.Height*2, 0.6)

	for beat := 1; beat <= beatsAhead; beat++ {
		distance := (float64(beat) - phase) / beatsAhead // 1 at the edges
		offset := float32(distance) * centre
		// Marks fade in as they arrive.
		opacity := 1 - 0.75*distance
		for _, x := range []float32{centre - offset, centre + offset} {
			rect(x-markWidth/2, a.Y, markWidth, a.Height, opacity)
		}
	}

	flash := math.Exp(-phase * period / flashSeconds)
	if flash > 0.01 {
		width := a.FlashWidth * float32(0.25+0.75*flash)
		rect(centre-width/2, a.Y-a.Height/2, width, a.Height*2, flash)
	}
}
