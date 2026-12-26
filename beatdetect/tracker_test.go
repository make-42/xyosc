package beatdetect

import (
	"math"
	"math/rand"
	"testing"
)

const testRate = 48000

// drums renders a kick on every beat, snares on every other one and quieter
// hi-hats in between. Some hits are dropped to mimic fills.
func drums(bpm, seconds, dropped float64) []float64 {
	random := rand.New(rand.NewSource(1))
	out := make([]float64, int(seconds*testRate))
	hit := func(at, frequency, noise, gain, length float64) {
		start := int(at * testRate)
		for i := 0; i < int(length*testRate) && start+i < len(out); i++ {
			t := float64(i) / testRate
			sample := math.Sin(2*math.Pi*frequency*t)*(1-noise) + (random.Float64()*2-1)*noise
			out[start+i] += gain * math.Exp(-t*5/length) * sample
		}
	}
	period := 60 / bpm
	for beat := range int(seconds / period) {
		at := float64(beat) * period
		if random.Float64() >= dropped {
			hit(at, 55, 0, 0.8, 0.15)
		}
		if beat%2 == 1 {
			hit(at, 180, 0.7, 0.4, 0.1)
		}
		hit(at+period/2, 8000, 1, 0.15, 0.04)
	}
	return out
}

type reading struct{ now, bpm, sinceBeat float64 }

// track feeds the signal in the same sized pieces as the detector does.
func track(tracker *Tracker, signal []float64) []reading {
	var readings []reading
	const chunk = testRate / 10
	for end := chunk; end <= len(signal); end += chunk {
		tracker.Write(signal[end-chunk : end])
		if bpm, sinceBeat, ok := tracker.Estimate(); ok {
			readings = append(readings, reading{float64(end) / testRate, bpm, sinceBeat})
		}
	}
	return readings
}

func TestTempoAndPhase(t *testing.T) {
	for _, bpm := range []float64{90, 100, 120, 128, 140} {
		readings := track(NewTracker(testRate, 60, 220), drums(bpm, 30, 0.15))
		if len(readings) == 0 {
			t.Fatalf("%v BPM: nothing detected", bpm)
		}
		for _, r := range readings {
			if math.Abs(r.bpm/bpm-1) > 0.01 {
				t.Errorf("%v BPM: got %.2f at %.1fs", bpm, r.bpm, r.now)
				break
			}
			if off := math.Remainder(r.now-r.sinceBeat, 60/bpm); math.Abs(off) > 0.03 {
				t.Errorf("%v BPM: beat off by %.0f ms at %.1fs", bpm, off*1000, r.now)
				break
			}
		}
	}
}

// Very slow and very fast patterns also repeat convincingly at double or half
// their tempo. The configured range is how that gets settled.
func TestRangeSettlesOctave(t *testing.T) {
	for _, c := range []struct{ bpm, minBPM, maxBPM float64 }{{80, 60, 120}, {174, 100, 220}} {
		readings := track(NewTracker(testRate, c.minBPM, c.maxBPM), drums(c.bpm, 30, 0.15))
		if len(readings) == 0 {
			t.Fatalf("%v BPM: nothing detected", c.bpm)
		}
		if got := readings[len(readings)-1].bpm; math.Abs(got/c.bpm-1) > 0.01 {
			t.Errorf("%v BPM: got %.2f", c.bpm, got)
		}
	}
}

func TestQuietMusicIsNotSilence(t *testing.T) {
	signal := drums(120, 15, 0)
	for i := range signal {
		signal[i] *= 0.02
	}
	if len(track(NewTracker(testRate, 60, 220), signal)) == 0 {
		t.Fatal("nothing detected")
	}
}

func TestTempoChange(t *testing.T) {
	readings := track(NewTracker(testRate, 60, 220), append(drums(100, 20, 0), drums(132, 30, 0)...))
	for _, r := range readings {
		if r.now > 32 && math.Abs(r.bpm/132-1) > 0.01 {
			t.Fatalf("still at %.2f BPM %.1fs after the change", r.bpm, r.now-20)
		}
	}
}

func TestSilence(t *testing.T) {
	if readings := track(NewTracker(testRate, 60, 220), make([]float64, 10*testRate)); len(readings) != 0 {
		t.Fatalf("detected %.2f BPM in silence", readings[0].bpm)
	}
}

func BenchmarkEstimate(b *testing.B) {
	tracker := NewTracker(testRate, 60, 220)
	signal := drums(128, 20, 0)
	tracker.Write(signal)
	tracker.Estimate()
	for b.Loop() {
		tracker.Write(signal[:testRate/10])
		tracker.Estimate()
	}
}
