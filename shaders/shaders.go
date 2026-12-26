package shaders

import (
	"log"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/ztrue/tracerr"

	"xyosc/config"
	"xyosc/utils"

	_ "embed"
)

//go:embed assets/glow.go
var glowCode []byte

//go:embed assets/chromaticabberation.go
var chromaticabberationCode []byte

//go:embed assets/chromaticabberation2.go
var chromaticabberation2Code []byte

//go:embed assets/noise.go
var noiseCode []byte

//go:embed assets/gammacorrection.go
var gammaCorrectionCode []byte

//go:embed assets/gammacorrectionalphafriendly.go
var gammaCorrectionAlphaFriendlyCode []byte

//go:embed assets/crt.go
var crtCode []byte

//go:embed assets/crtcurve.go
var crtCurveCode []byte

var Shaders map[string]*ebiten.Shader

type ShaderRenderStep struct {
	Shader    *ebiten.Shader
	Arguments map[string]any
	TimeScale float32
	// Phosphor marks the built-in halo, which takes several passes and so is not
	// a single shader.
	Phosphor bool
}

var ShaderRenderList = []ShaderRenderStep{}
var ModeLastShaderRenderListGenerated = -1
var PresetLastShaderRenderListGenerated = -1
var SelectedPreset [config.ModeCount]int

// Argument returns a numeric argument of a step, or fallback without one. The
// config file may hold it as an integer.
func (s ShaderRenderStep) Argument(name string, fallback float32) float32 {
	switch v := s.Arguments[name].(type) {
	case float64:
		return float32(v)
	case int:
		return float32(v)
	}
	return fallback
}

func GenShaderRenderList() {
	mode := config.Config.App.DefaultMode
	if mode != ModeLastShaderRenderListGenerated || SelectedPreset[mode] != PresetLastShaderRenderListGenerated {
		ModeLastShaderRenderListGenerated = mode
		ShaderRenderList = []ShaderRenderStep{}
		presetsList := config.Config.Shaders.ModePresetsList
		if len(presetsList) == 0 {
			PresetLastShaderRenderListGenerated = SelectedPreset[mode]
			return
		}
		// Config files written before a mode was added have no entry for it.
		modePresets := presetsList[min(mode, len(presetsList)-1)]
		SelectedPreset[mode] = SelectedPreset[mode] % len(modePresets)
		PresetLastShaderRenderListGenerated = SelectedPreset[mode]
		for _, shader := range config.Config.Shaders.Presets[modePresets[SelectedPreset[mode]]] {
			ShaderRenderList = append(ShaderRenderList, ShaderRenderStep{
				Shader:    Shaders[shader.Name],
				Arguments: shader.Arguments,
				TimeScale: shader.TimeScale,
				Phosphor:  shader.Name == "phosphor",
			})
		}
	}
}

func Init() {
	var err error
	Shaders = make(map[string]*ebiten.Shader)
	// Built-in shaders
	Shaders["glow"], err = ebiten.NewShader([]byte(glowCode))
	utils.CheckError(tracerr.Wrap(err))
	Shaders["chromaticabberation"], err = ebiten.NewShader([]byte(chromaticabberationCode))
	utils.CheckError(tracerr.Wrap(err))
	Shaders["chromaticabberation2"], err = ebiten.NewShader([]byte(chromaticabberation2Code))
	utils.CheckError(tracerr.Wrap(err))
	Shaders["noise"], err = ebiten.NewShader([]byte(noiseCode))
	utils.CheckError(tracerr.Wrap(err))
	Shaders["gammacorrection"], err = ebiten.NewShader([]byte(gammaCorrectionCode))
	utils.CheckError(tracerr.Wrap(err))
	Shaders["gammacorrectionalphafriendly"], err = ebiten.NewShader([]byte(gammaCorrectionAlphaFriendlyCode))
	utils.CheckError(tracerr.Wrap(err))
	Shaders["crt"], err = ebiten.NewShader([]byte(crtCode))
	utils.CheckError(tracerr.Wrap(err))
	Shaders["crtcurve"], err = ebiten.NewShader([]byte(crtCurveCode))
	utils.CheckError(tracerr.Wrap(err))

	// Custom shaders
	for shaderName, shaderCode := range config.Config.Shaders.CustomShaderCode {
		Shaders["custom/"+shaderName], err = ebiten.NewShader([]byte(shaderCode))
		if err != nil {
			log.Println("Couldn't compile", shaderName, "shader.")
			log.Fatal(err)
		}
	}

}
