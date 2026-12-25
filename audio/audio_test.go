package audio

import (
	"encoding/binary"
	"math"
	"slices"
	"testing"
)

func TestWriteSamplesWraps(t *testing.T) {
	SampleRingBufferUnsafe = make([]float32, 8)
	WriteHeadPosition = 6

	var raw []byte
	for _, v := range []float32{1, 2, 3, 4} {
		raw = binary.NativeEndian.AppendUint32(raw, math.Float32bits(v))
	}
	writeSamples(raw)

	want := []float32{3, 4, 0, 0, 0, 0, 1, 2}
	if !slices.Equal(SampleRingBufferUnsafe, want) || WriteHeadPosition != 2 {
		t.Fatalf("got %v head %d", SampleRingBufferUnsafe, WriteHeadPosition)
	}
}
