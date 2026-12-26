package beatdetect

import (
	"math"
	"math/cmplx"

	"github.com/argusdusty/gofft"
)

const (
	onsetRate      = 200.0  // onset envelope frames per second
	historySeconds = 12.0   // how much of the envelope tempo is estimated over
	minSeconds     = 4.0    // how much is needed before the first estimate
	windowSeconds  = 0.04   // minimum STFT window length
	bandCount      = 36     // log spaced bands the spectrum is grouped into
	lowBandHz      = 200.0  // upper edge of the bands that carry the kick
	beliefSeconds  = 4.0    // time constant of the average over tempo probabilities
	switchMargin   = 1.3    // how much more probable a new tempo has to be
	followRange    = 0.04   // relative tempo drift that is followed immediately
	levelSeconds   = 0.15   // half width of the average removed from the envelope
	smoothFrames   = 2.0    // gaussian blur of the envelope, to forgive timing jitter
	compression    = 20.0   // of band magnitudes before taking differences
	silenceLevel   = 0.001  // peak amplitude below this (-60 dB) is silence
	silenceSeconds = 2.0    // for this long
	onsetDelay     = 0.0125 // seconds from a transient to its envelope peak
)

// Tracker estimates tempo and beat position from a mono signal.
type Tracker struct {
	minBPM, maxBPM float64

	hop       int
	frameRate float64
	window    []float64
	input     []float64 // the last len(window) samples
	pending   int       // samples received since the last frame
	spectrum  []complex128
	bandEdges []int
	lowBands  int
	previous  []float64

	flux    []float64 // ring of onset strengths over all bands
	lowFlux []float64 // the same for the low bands only
	peaks   []float64 // and the peak amplitude of each frame
	head    int
	filled  int
	frames  int // frames since the last estimate

	tempi     []float64 // the tempi the model chooses between
	belief    []float64 // the probability of each, averaged over time
	period    float64   // beat period in frames, 0 while unlocked
	sinceBeat float64   // frames from the last beat to the newest frame
}

// NewTracker expects samples at sampleRate and reports tempi within [minBPM, maxBPM].
func NewTracker(sampleRate, minBPM, maxBPM float64) *Tracker {
	size := 1
	for float64(size) < sampleRate*windowSeconds {
		size *= 2
	}
	t := &Tracker{
		minBPM:   minBPM,
		maxBPM:   maxBPM,
		hop:      max(1, int(math.Round(sampleRate/onsetRate))),
		input:    make([]float64, size),
		window:   make([]float64, size),
		spectrum: make([]complex128, size),
		tempi:    candidateTempi(minBPM, maxBPM),
	}
	t.frameRate = sampleRate / float64(t.hop)
	for i := range t.window {
		t.window[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(size))
	}

	low, high := 30.0, min(16000.0, sampleRate/2)
	last := 0
	for i := range bandCount + 1 {
		frequency := low * math.Pow(high/low, float64(i)/bandCount)
		bin := min(size/2, max(1, int(math.Round(frequency*float64(size)/sampleRate))))
		// The lowest bands are narrower than a bin.
		if bin > last {
			t.bandEdges = append(t.bandEdges, bin)
			last = bin
		}
	}
	t.previous = make([]float64, len(t.bandEdges)-1)
	for _, bin := range t.bandEdges[:len(t.previous)] {
		if float64(bin)*sampleRate/float64(size) < lowBandHz {
			t.lowBands++
		}
	}

	length := int(historySeconds * t.frameRate)
	t.flux = make([]float64, length)
	t.lowFlux = make([]float64, length)
	t.peaks = make([]float64, length)
	return t
}

// Write consumes the samples that follow those of the previous call.
func (t *Tracker) Write(samples []float64) {
	for len(samples) > 0 {
		n := min(t.hop-t.pending, len(samples))
		copy(t.input, t.input[n:])
		copy(t.input[len(t.input)-n:], samples[:n])
		samples = samples[n:]
		t.pending += n
		if t.pending == t.hop {
			t.pending = 0
			t.analyseFrame()
		}
	}
}

// analyseFrame appends the spectral flux of the current window to the envelopes.
func (t *Tracker) analyseFrame() {
	for i, sample := range t.input {
		t.spectrum[i] = complex(sample*t.window[i], 0)
	}
	if err := gofft.FFT(t.spectrum); err != nil {
		panic(err) // the window length is a power of two
	}
	scale := 4 / float64(len(t.input))
	flux, lowFlux := 0.0, 0.0
	for band := range t.previous {
		magnitude := 0.0
		for bin := t.bandEdges[band]; bin < t.bandEdges[band+1]; bin++ {
			magnitude += cmplx.Abs(t.spectrum[bin])
		}
		// Compression lets quiet hi-hats count next to loud kicks.
		level := math.Log1p(compression * magnitude * scale)
		rise := max(0, level-t.previous[band])
		t.previous[band] = level
		flux += rise
		if band < t.lowBands {
			lowFlux += rise
		}
	}
	t.flux[t.head] = flux / float64(len(t.previous))
	t.lowFlux[t.head] = lowFlux / float64(max(1, t.lowBands))
	peak := 0.0
	for _, sample := range t.input[len(t.input)-t.hop:] {
		peak = max(peak, math.Abs(sample))
	}
	t.peaks[t.head] = peak
	t.head = (t.head + 1) % len(t.flux)
	t.filled = min(t.filled+1, len(t.flux))
	t.frames++
}

// envelope returns the history oldest first, with the slowly varying level removed.
func (t *Tracker) envelope(ring []float64) []float64 {
	raw := make([]float64, t.filled)
	for i := range raw {
		raw[i] = ring[(t.head-t.filled+i+len(ring))%len(ring)]
	}
	half := int(t.frameRate * levelSeconds)
	sums := make([]float64, len(raw)+1)
	for i, v := range raw {
		sums[i+1] = sums[i] + v
	}
	out := make([]float64, len(raw))
	for i, v := range raw {
		from, to := max(0, i-half), min(len(raw), i+half+1)
		out[i] = max(0, v-(sums[to]-sums[from])/float64(to-from))
	}
	return blur(out)
}

func blur(x []float64) []float64 {
	radius := int(3 * smoothFrames)
	kernel := make([]float64, 2*radius+1)
	total := 0.0
	for i := range kernel {
		d := float64(i - radius)
		kernel[i] = math.Exp(-d * d / (2 * smoothFrames * smoothFrames))
		total += kernel[i]
	}
	out := make([]float64, len(x))
	for i := range out {
		for k, weight := range kernel {
			if j := i + k - radius; j >= 0 && j < len(x) {
				out[i] += x[j] * weight / total
			}
		}
	}
	return out
}

// autocorrelate returns the normalised autocorrelation of x up to maxLag.
func autocorrelate(x []float64, maxLag int) []float64 {
	mean := 0.0
	for _, v := range x {
		mean += v
	}
	mean /= float64(len(x))

	size := 1
	for size < len(x)+maxLag {
		size *= 2
	}
	buffer := make([]complex128, size)
	for i, v := range x {
		buffer[i] = complex(v-mean, 0)
	}
	if err := gofft.FFT(buffer); err != nil {
		panic(err) // size is a power of two
	}
	for i, v := range buffer {
		buffer[i] = complex(real(v)*real(v)+imag(v)*imag(v), 0)
	}
	if err := gofft.IFFT(buffer); err != nil {
		panic(err)
	}

	out := make([]float64, maxLag+1)
	zero := real(buffer[0]) / float64(len(x))
	if zero <= 0 {
		return out
	}
	for lag := range out {
		// Longer lags overlap less, so compare averages and not sums.
		out[lag] = real(buffer[lag]) / float64(len(x)-lag) / zero
	}
	return out
}

func at(x []float64, position float64) float64 {
	i := int(position)
	if position < 0 || i+1 >= len(x) {
		return 0
	}
	fraction := position - float64(i)
	return x[i]*(1-fraction) + x[i+1]*fraction
}

// refine moves period onto the autocorrelation peaks for sub frame precision.
func refine(acf []float64, period float64) float64 {
	sum, weights := 0.0, 0.0
	for k := 1; k <= 4; k++ {
		centre := int(math.Round(period * float64(k)))
		radius := 1 + k
		if centre+radius+1 >= len(acf) {
			break
		}
		peak := centre - radius
		for lag := centre - radius; lag <= centre+radius; lag++ {
			if acf[lag] > acf[peak] {
				peak = lag
			}
		}
		if acf[peak] <= 0 || peak == centre-radius || peak == centre+radius {
			continue
		}
		exact := float64(peak) + parabolicOffset(acf[peak-1], acf[peak], acf[peak+1])
		// A peak k periods out pins the period down k times more precisely.
		sum += exact * acf[peak]
		weights += float64(k) * acf[peak]
	}
	if weights == 0 {
		return period
	}
	return sum / weights
}

func parabolicOffset(before, peak, after float64) float64 {
	curvature := before - 2*peak + after
	if curvature >= 0 {
		return 0
	}
	return max(-0.5, min(0.5, 0.5*(before-after)/curvature))
}

// nearby returns the most probable candidate within reach of bpm, and the
// probability around it.
func (t *Tracker) nearby(bpm float64) (int, float64) {
	best, mass := -1, 0.0
	for i, tempo := range t.tempi {
		if math.Abs(tempo/bpm-1) > followRange {
			continue
		}
		mass += t.belief[i]
		if best < 0 || t.belief[i] > t.belief[best] {
			best = i
		}
	}
	return best, mass
}

// updatePeriod follows gradual drift and only jumps once another tempo has
// become clearly more probable.
func (t *Tracker) updatePeriod(envelope, low []float64, elapsed float64) {
	acf, features := tempoFeatures(envelope, t.frameRate, t.tempi)
	lowACF, lowFeatures := tempoFeatures(low, t.frameRate, t.tempi)
	for i := range features {
		features[i] = append(features[i], lowFeatures[i]...)
	}
	probabilities := tempoProbabilities(features, t.tempi)

	weight := 1.0
	if t.belief == nil {
		t.belief = make([]float64, len(t.tempi))
	} else {
		weight = min(1, elapsed/beliefSeconds)
	}
	best := 0
	for i, p := range probabilities {
		t.belief[i] += (p - t.belief[i]) * weight
		if t.belief[i] > t.belief[best] {
			best = i
		}
	}

	chosen := t.tempi[best]
	if t.period != 0 {
		current := 60 * t.frameRate / t.period
		near, mass := t.nearby(current)
		if _, bestMass := t.nearby(chosen); near >= 0 && bestMass <= mass*switchMargin {
			chosen = t.tempi[near]
		}
	}

	// The candidates are coarse, so take the exact period from the signal.
	for i := range acf {
		acf[i] += lowACF[i]
	}
	period := refine(acf, 60*t.frameRate/chosen)
	if t.period == 0 || math.Abs(period/t.period-1) > followRange {
		t.period = period
	} else {
		t.period += (period - t.period) * min(1, 2*elapsed)
	}
}

// Confidence is the probability the model gives to the reported tempo, from 0 to 1.
func (t *Tracker) Confidence() float64 {
	if t.period == 0 {
		return 0
	}
	_, mass := t.nearby(60 * t.frameRate / t.period)
	return min(1, mass)
}

// beatOffset returns how many frames before the newest one the last beat fell.
func (t *Tracker) beatOffset(envelope []float64, expected float64) float64 {
	steps := int(math.Ceil(t.period))
	scores := make([]float64, steps)
	for offset := range scores {
		position := float64(len(envelope)-1) - float64(offset)
		weight := 1.0
		for position >= 0 {
			scores[offset] += weight * at(envelope, position)
			position -= t.period
			weight *= 0.9 // recent beats matter most
		}
		if expected >= 0 {
			distance := math.Remainder(float64(offset)-expected, t.period) / t.period
			// Favour continuity, or the phase hops onto loud offbeats.
			scores[offset] *= 1 + 0.5*math.Exp(-distance*distance/(2*0.1*0.1))
		}
	}
	best := 0
	for offset, s := range scores {
		if s > scores[best] {
			best = offset
		}
	}
	return float64(best) + parabolicOffset(scores[(best-1+steps)%steps], scores[best], scores[(best+1)%steps])
}

func (t *Tracker) silent() bool {
	for i := 1; i <= min(t.filled, int(silenceSeconds*t.frameRate)); i++ {
		if t.peaks[(t.head-i+len(t.peaks))%len(t.peaks)] >= silenceLevel {
			return false
		}
	}
	return true
}

// Estimate returns the tempo and how long before the newest sample the last
// beat fell, in seconds. ok is false while there is nothing to report.
func (t *Tracker) Estimate() (bpm, sinceBeat float64, ok bool) {
	elapsed := float64(t.frames) / t.frameRate
	if t.frames == 0 || float64(t.filled) < minSeconds*t.frameRate {
		return 0, 0, false
	}
	expected := -1.0
	if t.period != 0 {
		expected = math.Mod(t.sinceBeat+float64(t.frames), t.period)
	}
	t.frames = 0

	if t.silent() {
		return 0, 0, false
	}

	envelope, low := t.envelope(t.flux), t.envelope(t.lowFlux)
	t.updatePeriod(envelope, low, elapsed)

	// The kick marks the beat more reliably than the busier high end.
	for i, v := range low {
		envelope[i] += v
	}
	t.sinceBeat = t.beatOffset(envelope, expected)

	sinceBeat = (t.sinceBeat+float64(t.pending)/float64(t.hop))/t.frameRate + onsetDelay
	return 60 * t.frameRate / t.period, sinceBeat, true
}
