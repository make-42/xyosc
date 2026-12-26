// Package chladni simulates sand on a vibrating plate: grains are shaken away
// from the antinodes of the excited plate modes and settle on the nodal lines.
package chladni

import (
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"sync"

	"xyosc/config"
)

const (
	gridSize      = 192 // samples per axis of a precomputed mode shape
	maxModeNumber = 32  // higher modes are too fine for the grid
	activeWeight  = 0.01
	// Below this, starting another goroutine costs more than it saves.
	minGrainsPerWorker = 1000
)

type mode struct {
	m, n  int
	k     float64   // wavenumber in units of pi, the eigenfrequency is base*k*k
	alpha float64   // circular plates only: radial wavenumber
	grid  []float32 // displacement normalised to [-1, 1], computed on first use
}

type activeMode struct {
	grid   []float32
	k      float64
	weight float64
}

type grain struct {
	x, y float64 // in [0, 1]
}

type plate struct {
	cfg     config.ChladniConfig
	circle  bool
	modes   []mode
	weights []float64
	targets []float64
	grains  []grain
}

// peak is a spectral peak: frequency in Hz and amplitude in full scale units.
type peak struct {
	freq, amp float64
}

func newPlate(cfg config.ChladniConfig) *plate {
	cfg.MaxModeNumber = min(max(cfg.MaxModeNumber, 2), maxModeNumber)
	cfg.ModeCount = max(cfg.ModeCount, 1)
	cfg.GrainCount = max(cfg.GrainCount, 0)
	if cfg.BaseFrequency <= 0 {
		cfg.BaseFrequency = config.DefaultConfig.Chladni.BaseFrequency
	}
	p := &plate{cfg: cfg, circle: cfg.Shape == "circle"}
	if p.circle {
		p.modes = circleModes(cfg.MaxModeNumber)
	} else {
		p.modes = squareModes(cfg.MaxModeNumber, cfg.Symmetric)
	}
	p.weights = make([]float64, len(p.modes))
	p.targets = make([]float64, len(p.modes))
	p.grains = make([]grain, cfg.GrainCount)
	for i := range p.grains {
		p.grains[i] = p.randomGrain()
	}
	return p
}

// randomGrain returns a grain dropped anywhere on the plate.
func (p *plate) randomGrain() grain {
	for {
		g := grain{rand.Float64(), rand.Float64()}
		if !p.circle || math.Hypot(g.x-0.5, g.y-0.5) <= 0.5 {
			return g
		}
	}
}

// squareModes lists the modes cos(m pi x)cos(n pi y) +/- cos(n pi x)cos(m pi y).
// The difference is identically zero for m == n, so those only exist when
// symmetric is set.
func squareModes(maxNumber int, symmetric bool) []mode {
	var modes []mode
	for n := 1; n <= maxNumber; n++ {
		for m := 0; m <= n; m++ {
			if m == n && !symmetric {
				continue
			}
			modes = append(modes, mode{m: m, n: n, k: math.Hypot(float64(m), float64(n))})
		}
	}
	return modes
}

// circleModes lists modes J_m(alpha r)cos(m theta) with a free rim, that is
// J_m'(alpha) = 0. m counts nodal diameters and n nodal circles.
func circleModes(maxNumber int) []mode {
	var modes []mode
	for m := 0; m <= maxNumber; m++ {
		derivative := func(x float64) float64 {
			return (math.Jn(m-1, x) - math.Jn(m+1, x)) / 2
		}
		const step = 0.1
		x, prev := 0.5, derivative(0.5)
		for n := 1; n <= maxNumber; {
			next := derivative(x + step)
			if prev*next < 0 {
				lo, hi := x, x+step
				for range 40 {
					mid := (lo + hi) / 2
					if derivative(lo)*derivative(mid) <= 0 {
						hi = mid
					} else {
						lo = mid
					}
				}
				alpha := (lo + hi) / 2
				modes = append(modes, mode{m: m, n: n, k: alpha / math.Pi, alpha: alpha})
				n++
			}
			x, prev = x+step, next
		}
	}
	return modes
}

func (p *plate) frequency(i int) float64 {
	return p.cfg.BaseFrequency * p.modes[i].k * p.modes[i].k
}

func (p *plate) shape(i int) []float32 {
	md := &p.modes[i]
	if md.grid != nil {
		return md.grid
	}
	grid := make([]float32, gridSize*gridSize)
	sign := -1.0
	if p.cfg.Symmetric {
		sign = 1.0
	}
	largest := 0.0
	for row := range gridSize {
		y := float64(row) / (gridSize - 1)
		for col := range gridSize {
			x := float64(col) / (gridSize - 1)
			var u float64
			if p.circle {
				dx, dy := 2*x-1, 2*y-1
				u = math.Jn(md.m, md.alpha*math.Hypot(dx, dy)) * math.Cos(float64(md.m)*math.Atan2(dy, dx))
			} else {
				a, b := float64(md.m)*math.Pi, float64(md.n)*math.Pi
				u = math.Cos(a*x)*math.Cos(b*y) + sign*math.Cos(b*x)*math.Cos(a*y)
			}
			grid[row*gridSize+col] = float32(u)
			// The corners of a circular plate's grid are off the plate.
			if !p.circle || math.Hypot(2*x-1, 2*y-1) <= 1 {
				largest = max(largest, math.Abs(u))
			}
		}
	}
	for i := range grid {
		grid[i] /= float32(largest)
	}
	md.grid = grid
	return grid
}

// nearestMode returns the mode whose eigenfrequency is closest in pitch.
func (p *plate) nearestMode(freq float64) int {
	best, bestDistance := 0, math.Inf(1)
	for i := range p.modes {
		if d := math.Abs(math.Log(freq / p.frequency(i))); d < bestDistance {
			best, bestDistance = i, d
		}
	}
	return best
}

// excite moves the mode weights towards the modes resonating with the peaks,
// which must be sorted from loudest to quietest.
func (p *plate) excite(peaks []peak, deltaTime float64) {
	clear(p.targets)
	excited := 0
	for _, pk := range peaks {
		if excited == p.cfg.ModeCount {
			break
		}
		i := p.nearestMode(pk.freq)
		if p.targets[i] != 0 {
			continue
		}
		p.targets[i] = pk.amp / peaks[0].amp
		excited++
	}
	// Keep the last figure through silence.
	if excited == 0 {
		return
	}
	blend := 1.0
	if p.cfg.ModeResponse > 0 {
		blend = min(1, deltaTime*p.cfg.ModeResponse)
	}
	for i := range p.weights {
		p.weights[i] += (p.targets[i] - p.weights[i]) * blend
	}
}

func (p *plate) activeModes() []activeMode {
	var active []activeMode
	for i, w := range p.weights {
		if w > activeWeight {
			active = append(active, activeMode{grid: p.shape(i), k: p.modes[i].k, weight: w})
		}
	}
	// Bound the cost while the figure is changing quickly.
	slices.SortFunc(active, func(a, b activeMode) int {
		switch {
		case a.weight > b.weight:
			return -1
		case a.weight < b.weight:
			return 1
		}
		return 0
	})
	return active[:min(len(active), 2*p.cfg.ModeCount)]
}

// sample returns the displacement at (x, y) and its gradient divided by the
// wavenumber, so that coarse and fine figures have comparable slopes.
func sample(active []activeMode, x, y float64) (u, gx, gy float64) {
	fx := min(max(x, 0), 1) * (gridSize - 1)
	fy := min(max(y, 0), 1) * (gridSize - 1)
	col, row := min(int(fx), gridSize-2), min(int(fy), gridSize-2)
	tx, ty := fx-float64(col), fy-float64(row)
	idx := row*gridSize + col
	total := 0.0
	for _, a := range active {
		v00, v10 := float64(a.grid[idx]), float64(a.grid[idx+1])
		v01, v11 := float64(a.grid[idx+gridSize]), float64(a.grid[idx+gridSize+1])
		top, bottom := v00+(v10-v00)*tx, v01+(v11-v01)*tx
		u += a.weight * (top + (bottom-top)*ty)
		gx += a.weight * ((v10-v00)*(1-ty) + (v11-v01)*ty) / a.k
		gy += a.weight * (bottom - top) / a.k
		total += a.weight
	}
	if total == 0 {
		return 0, 0, 0
	}
	return u / total, gx / total, gy / total
}

// step shakes the grains. drive in [0, 1] is how hard the plate vibrates.
func (p *plate) step(drive, deltaTime float64) {
	active := p.activeModes()
	if len(active) == 0 || drive <= 0 {
		return
	}
	settle := p.cfg.SettleSpeed * drive * deltaTime
	jitter := p.cfg.Jitter * drive * math.Sqrt(deltaTime)
	// Some nodal lines are shared by many modes (x = y is in every subtracted
	// square mode), so sand would collect there for good. Sprinkling a few
	// grains back over the plate lets it leave.
	resprinkle := p.cfg.ResprinkleRate * drive * deltaTime

	// Grains do not interact, so they are moved on all cores. The random number
	// functions are safe for concurrent use.
	workers := max(1, min(runtime.GOMAXPROCS(0), len(p.grains)/minGrainsPerWorker))
	size := (len(p.grains) + workers - 1) / workers
	var wg sync.WaitGroup
	for start := size; start < len(p.grains); start += size {
		chunk := p.grains[start:min(start+size, len(p.grains))]
		wg.Go(func() { p.move(chunk, active, settle, jitter, resprinkle) })
	}
	p.move(p.grains[:min(size, len(p.grains))], active, settle, jitter, resprinkle)
	wg.Wait()
}

func (p *plate) move(grains []grain, active []activeMode, settle, jitter, resprinkle float64) {
	for i := range grains {
		g := &grains[i]
		if rand.Float64() < resprinkle {
			*g = p.randomGrain()
			continue
		}
		u, gx, gy := sample(active, g.x, g.y)
		// Drift downhill in |u|, plus a random kick; both vanish on nodal lines.
		if slope := math.Hypot(gx, gy); slope > 0 {
			g.x -= u * gx / slope * settle
			g.y -= u * gy / slope * settle
		}
		kick := math.Abs(u) * jitter
		g.x += rand.NormFloat64() * kick
		g.y += rand.NormFloat64() * kick
		p.confine(g)
	}
}

func (p *plate) confine(g *grain) {
	if p.circle {
		dx, dy := g.x-0.5, g.y-0.5
		if r := math.Hypot(dx, dy); r > 0.5 {
			g.x, g.y = 0.5+dx*0.5/r, 0.5+dy*0.5/r
		}
		return
	}
	g.x = min(max(g.x, 0), 1)
	g.y = min(max(g.y, 0), 1)
}

// findPeaks returns the local maxima of an FFT spectrum between the two cutoff
// fractions that are louder than threshold, loudest first. windowSum is the sum
// of the window applied before the transform.
func findPeaks(spectrum []complex128, sampleRate, windowSum, lowCutOffFrac, highCutOffFrac, threshold float64) []peak {
	size := len(spectrum)
	magnitude := func(i int) float64 {
		return 2 * math.Hypot(real(spectrum[i]), imag(spectrum[i])) / windowSum
	}
	// Bins above size/2 mirror the lower ones.
	first := max(1, int(lowCutOffFrac*float64(size)))
	last := min(size/2-1, int(highCutOffFrac*float64(size)))
	var peaks []peak
	for i := first; i <= last; i++ {
		a, b, c := magnitude(i-1), magnitude(i), magnitude(i+1)
		if b < threshold || b <= a || b < c {
			continue
		}
		// Parabolic interpolation recovers the frequency between bins.
		offset := 0.0
		if d := a - 2*b + c; d != 0 {
			offset = (a - c) / (2 * d)
		}
		peaks = append(peaks, peak{freq: (float64(i) + offset) * sampleRate / float64(size), amp: b})
	}
	slices.SortFunc(peaks, func(a, b peak) int {
		switch {
		case a.amp > b.amp:
			return -1
		case a.amp < b.amp:
			return 1
		}
		return 0
	})
	return peaks
}
