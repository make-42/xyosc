package align

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestCorrelateSine(t *testing.T) {
	const n = 8192
	signal := make([]float64, n)
	for i := range signal {
		signal[i] = rand.Float64()*2 - 1
	}
	out := make([]float64, n)
	for _, period := range []float64{2, 7.5, 100.25, 872.7, 5000, 20000} {
		correlateSine(out, signal, period)
		for _, k := range []int{0, 1, 500, n / 2, n - 2, n - 1} {
			want := 0.0
			for i := range min(n, int(period)) {
				want += signal[(k+1+i)%n] * math.Sin(float64(i)*2*math.Pi/period)
			}
			if math.Abs(out[k]-want) > 1e-7 {
				t.Errorf("period %v, index %d: got %v, want %v", period, k, out[k], want)
			}
		}
	}
}
