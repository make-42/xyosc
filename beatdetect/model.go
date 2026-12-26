package beatdetect

import (
	"math"
	"math/cmplx"

	"github.com/argusdusty/gofft"
)

// The tempo model rates each candidate tempo by how strongly the onsets repeat
// at intervals and frequencies related to it, such as half a beat or a bar. A
// hand written formula tends to settle on two thirds or three halves of the
// right tempo; weights fitted to real music do so much less often.

const (
	candidatesPerOctave = 36
	fourierSize         = 32768
)

var (
	// intervals, in beats, looked up in the autocorrelation
	lagRatios = []float64{0.125, 0.25, 1.0 / 3, 0.5, 2.0 / 3, 0.75, 1, 1.25, 4.0 / 3, 1.5, 1.75, 2, 2.5, 3, 4, 5, 6, 8, 12, 16}
	// frequencies, relative to the tempo, looked up in the spectrum
	frequencyRatios = []float64{0.25, 1.0 / 3, 0.5, 2.0 / 3, 0.75, 1, 1.25, 4.0 / 3, 1.5, 1.75, 2, 3, 4, 6, 8}
)

type network struct {
	first      [][]float64
	firstBias  []float64
	second     [][]float64
	secondBias []float64
	output     []float64
}

func candidateTempi(minBPM, maxBPM float64) []float64 {
	count := int(math.Log2(maxBPM/minBPM)*candidatesPerOctave) + 1
	tempi := make([]float64, count)
	for i := range tempi {
		tempi[i] = minBPM * math.Pow(2, float64(i)/candidatesPerOctave)
	}
	return tempi
}

// tempoFeatures returns the autocorrelation of the envelope, and for every
// tempo how much the envelope repeats around it.
func tempoFeatures(envelope []float64, frameRate float64, tempi []float64) ([]float64, [][]float64) {
	n := len(envelope)
	acf := autocorrelate(envelope, n*3/4-1)

	// Tolerate intervals that are a couple of frames off.
	widened := make([]float64, len(acf))
	for i := range widened {
		widened[i] = acf[i]
		for j := max(0, i-2); j <= min(len(acf)-1, i+2); j++ {
			widened[i] = max(widened[i], acf[j])
		}
	}

	mean := 0.0
	for _, v := range envelope {
		mean += v / float64(n)
	}
	buffer := make([]complex128, fourierSize)
	total := 0.0
	for i, v := range envelope {
		window := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n))
		buffer[i] = complex((v-mean)*window, 0)
		total += v * window
	}
	if err := gofft.FFT(buffer); err != nil {
		panic(err) // fourierSize is a power of two
	}
	spectrum := make([]float64, fourierSize/2+1)
	for i := range spectrum {
		spectrum[i] = cmplx.Abs(buffer[i]) / max(total, 1e-12)
	}

	features := make([][]float64, len(tempi))
	for i, tempo := range tempi {
		row := make([]float64, 0, 2*(len(lagRatios)+len(frequencyRatios))+2)
		for _, ratio := range lagRatios {
			row = append(row, at(widened, ratio*60*frameRate/tempo))
		}
		for _, ratio := range frequencyRatios {
			row = append(row, at(spectrum, ratio*tempo/60/frameRate*fourierSize))
		}
		features[i] = row
	}
	return acf, features
}

// tempoProbabilities runs the model over the features of each tempo.
func tempoProbabilities(features [][]float64, tempi []float64) []float64 {
	total := make([]float64, len(tempi))
	scores := make([][]float64, len(tempoModel))
	for m := range scores {
		scores[m] = make([]float64, len(tempi))
	}
	input := make([]float64, len(featureMean))
	for i, tempo := range tempi {
		octave := math.Log2(tempo / 125)
		n := copy(input, features[i])
		input[n], input[n+1] = octave, octave*octave
		for j := range input {
			input[j] = (input[j] - featureMean[j]) / featureScale[j]
		}
		for m, net := range tempoModel {
			scores[m][i] = net.score(input)
		}
	}
	for _, s := range scores {
		highest := s[0]
		for _, v := range s {
			highest = max(highest, v)
		}
		sum := 0.0
		for i := range s {
			s[i] = math.Exp(s[i] - highest)
			sum += s[i]
		}
		for i := range s {
			total[i] += s[i] / sum / float64(len(scores))
		}
	}
	return total
}

func layer(input []float64, weights [][]float64, bias []float64) []float64 {
	out := make([]float64, len(weights))
	for i, row := range weights {
		sum := bias[i]
		for j, w := range row {
			sum += w * input[j]
		}
		out[i] = max(0, sum)
	}
	return out
}

func (net network) score(input []float64) float64 {
	hidden := layer(layer(input, net.first, net.firstBias), net.second, net.secondBias)
	sum := 0.0
	for i, v := range hidden {
		sum += v * net.output[i]
	}
	return sum
}
