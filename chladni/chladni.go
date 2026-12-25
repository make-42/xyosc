package chladni

import (
	"fmt"
	"image/color"
	"math"

	"github.com/argusdusty/gofft"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/ztrue/tracerr"

	"xyosc/config"
	"xyosc/fonts"
	"xyosc/kaiser"
	"xyosc/utils"
)

const (
	grainSpriteSize = 16
	maxDeltaTime    = 1. / 30 // keeps grains from teleporting after a stall
	fullDriveLevel  = 0.1     // peak amplitude that shakes the plate at full strength
)

var current *plate
var grainSprite *ebiten.Image
var dominantFreq float64

// CalcAndDraw consumes (overwrites) inputArray, which holds the raw samples.
func CalcAndDraw(screen *ebiten.Image, inputArray *[]complex128, lowCutOffFrac float64, highCutOffFrac float64, deltaTime float64) {
	cfg := config.Config.Chladni
	if current == nil {
		current = newPlate(cfg)
		grainSprite = ebiten.NewImage(grainSpriteSize, grainSpriteSize)
		vector.DrawFilledCircle(grainSprite, grainSpriteSize/2, grainSpriteSize/2, grainSpriteSize/2, color.White, true)
	}
	deltaTime = min(deltaTime, maxDeltaTime)

	windowSum := float64(len(*inputArray))
	if config.Config.Bars.UseWindowFn {
		windowSum = 0
		for i := range *inputArray {
			(*inputArray)[i] = complex(real((*inputArray)[i])*kaiser.WindowBuffer[i], 0)
			windowSum += kaiser.WindowBuffer[i]
		}
	}
	utils.CheckError(tracerr.Wrap(gofft.FFT(*inputArray)))
	gain := float64(config.Config.Audio.Gain)
	threshold := 0.0
	if gain > 0 {
		threshold = cfg.SilenceThreshold / gain
	}
	peaks := findPeaks(*inputArray, float64(config.Config.Audio.SampleRate), windowSum, lowCutOffFrac, highCutOffFrac, threshold)

	drive := 0.0
	dominantFreq = 0
	if len(peaks) > 0 && gain > 0 {
		dominantFreq = peaks[0].freq
		// Square root so that quiet passages still move the sand.
		drive = math.Sqrt(min(1, peaks[0].amp*gain/fullDriveLevel))
	}
	current.excite(peaks, deltaTime)
	current.step(drive, deltaTime)
	draw(screen)
}

func draw(screen *ebiten.Image) {
	cfg := config.Config.Chladni
	width, height := float64(config.Config.Window.Width), float64(config.Config.Window.Height)
	side := max(min(width, height)-2*cfg.Padding, 0)
	left, top := (width-side)/2, (height-side)/2

	if cfg.ShowOutline {
		if current.circle {
			vector.StrokeCircle(screen, float32(width/2), float32(height/2), float32(side/2), cfg.OutlineThickness, config.ThirdColorAdj, true)
		} else {
			vector.StrokeRect(screen, float32(left), float32(top), float32(side), float32(side), cfg.OutlineThickness, config.ThirdColorAdj, true)
		}
	}

	drawGrains(screen, cfg, left, top, side)

	if cfg.ShowFrequency && dominantFreq > 0 {
		md := current.modes[current.nearestMode(dominantFreq)]
		textOp := &text.DrawOptions{}
		textOp.GeoM.Translate(width/2, height-cfg.TextSize*1.5)
		textOp.LayoutOptions.PrimaryAlign = text.AlignCenter
		textOp.ColorScale.ScaleWithColor(color.RGBA{config.AccentColor.R, config.AccentColor.G, config.AccentColor.B, cfg.TextOpacity})
		text.Draw(screen, fmt.Sprintf("%.0f Hz  (%d, %d)", dominantFreq, md.m, md.n), &text.GoTextFace{
			Source: fonts.FontA,
			Size:   cfg.TextSize,
		}, textOp)
	}
}

var (
	grainVertices []ebiten.Vertex
	grainIndices  []uint16
)

// drawGrains submits all the grains as textured quads, in as few draw calls as
// uint16 indices allow.
func drawGrains(screen *ebiten.Image, cfg config.ChladniConfig, left, top, side float64) {
	const maxQuads = (math.MaxUint16 + 1) / 4
	r16, g16, b16, a16 := config.ParticleColor.RGBA()
	r, g, b, a := float32(r16)/0xffff, float32(g16)/0xffff, float32(b16)/0xffff, float32(a16)/0xffff
	op := &ebiten.DrawTrianglesOptions{
		Filter:         ebiten.FilterLinear,
		ColorScaleMode: ebiten.ColorScaleModePremultipliedAlpha,
	}
	size := float32(cfg.GrainSize)
	for grains := current.grains; len(grains) > 0; {
		batch := grains[:min(len(grains), maxQuads)]
		grains = grains[len(batch):]
		grainVertices, grainIndices = grainVertices[:0], grainIndices[:0]
		for i, gr := range batch {
			x := float32(left + gr.x*side - cfg.GrainSize/2)
			y := float32(top + gr.y*side - cfg.GrainSize/2)
			for _, c := range [4][2]float32{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
				grainVertices = append(grainVertices, ebiten.Vertex{
					DstX: x + c[0]*size, DstY: y + c[1]*size,
					SrcX: c[0] * grainSpriteSize, SrcY: c[1] * grainSpriteSize,
					ColorR: r, ColorG: g, ColorB: b, ColorA: a,
				})
			}
			base := uint16(4 * i)
			grainIndices = append(grainIndices, base, base+1, base+2, base+1, base+3, base+2)
		}
		screen.DrawTriangles(grainVertices, grainIndices, grainSprite, op)
	}
}
