package align

import "math"

// correlateSine sets out[n] to the sum of signal[(n+1+i)%N] * sin(2*pi*i/period)
// over the first period, N being the length of signal. That is the circular
// correlation of the signal with one cycle of a sine wave, computed as a sliding
// sum in a single pass instead of with Fourier transforms.
func correlateSine(out, signal []float64, period float64) {
	n := len(signal)
	length := min(n, int(period))
	if length <= 0 {
		clear(out)
		return
	}
	step := 2 * math.Pi / period
	// sum holds signal[start+i] * e^(j*i*step) for i below length.
	var re, im float64
	for i := range length {
		sin, cos := math.Sincos(float64(i) * step)
		re += signal[(1+i)%n] * cos
		im += signal[(1+i)%n] * sin
	}
	sinStep, cosStep := math.Sincos(step)
	sinLast, cosLast := math.Sincos(float64(length-1) * step)
	for k := range n {
		out[k] = im
		// Drop the oldest sample, turn the others back by one step and append the
		// next one.
		start := k + 1
		re -= signal[start%n]
		re, im = re*cosStep+im*sinStep, im*cosStep-re*sinStep
		next := signal[(start+length)%n]
		re += next * cosLast
		im += next * sinLast
	}
}
