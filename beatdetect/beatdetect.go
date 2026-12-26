package beatdetect

import (
	"sync"
	"time"

	"xyosc/audio"
	"xyosc/config"
)

var InterpolatedBPM float64 = 0.0
var CurrentBPM float64 = 0.0
var Confidence float64 = 0.0 // of CurrentBPM being right, from 0 to 1
var InterpolatedBeatTime time.Time = time.Now()
var CurrentBeatTime time.Time = time.Now()

var tracker *Tracker
var monoBuffer []float64
var readHeadPosition uint32

var isSafeToInterpolateBPMAndTiming sync.Mutex

func Start() {
	factor := max(1, config.Config.BeatDetection.DownSampleFactor)
	minBPM := config.Config.BeatDetection.MinBPM
	if minBPM <= 0 {
		minBPM = 60
	}
	maxBPM := max(config.Config.BeatDetection.MaxBPM, minBPM*2)
	tracker = NewTracker(float64(config.Config.Audio.SampleRate)/float64(factor), minBPM, maxBPM)
	readHeadPosition = audio.WriteHeadPosition
	for {
		DetectBeat()
		time.Sleep(time.Millisecond * time.Duration(config.Config.BeatDetection.IntervalMS))
	}
}

func InterpolateBeatTime(deltaTime float64) {
	if !isSafeToInterpolateBPMAndTiming.TryLock() {
		return
	}
	defer isSafeToInterpolateBPMAndTiming.Unlock()
	if CurrentBPM == 0 {
		return
	}
	if InterpolatedBPM == 0 {
		InterpolatedBPM = CurrentBPM
		InterpolatedBeatTime = CurrentBeatTime
	}
	InterpolatedBPM += (CurrentBPM - InterpolatedBPM) * min(1, config.Config.BeatDetection.BPMCorrectionSpeed*deltaTime)
	period := time.Duration(float64(time.Minute) / InterpolatedBPM)

	// Any beat will do as a reference, so correct towards the closest one.
	phaseError := CurrentBeatTime.Sub(InterpolatedBeatTime) % period
	if phaseError > period/2 {
		phaseError -= period
	} else if phaseError < -period/2 {
		phaseError += period
	}
	InterpolatedBeatTime = InterpolatedBeatTime.Add(time.Duration(float64(phaseError) * min(1, config.Config.BeatDetection.TimeCorrectionSpeed*deltaTime)))

	// Keep the reference recent, or a small change of tempo moves the phase a lot.
	// Stepping by two beats keeps the metronome swinging to the same side.
	InterpolatedBeatTime = InterpolatedBeatTime.Add(time.Since(InterpolatedBeatTime) / (2 * period) * 2 * period)
}

// DetectBeat feeds the audio captured since the last call to the tracker.
func DetectBeat() {
	size := config.Config.Buffers.RingBufferSize
	factor := max(1, config.Config.BeatDetection.DownSampleFactor)
	timeAtDump := time.Now()
	available := (size + audio.WriteHeadPosition - readHeadPosition) % size
	count := available / (2 * factor)

	monoBuffer = monoBuffer[:0]
	for i := uint32(0); i < count; i++ {
		sum := float32(0)
		for j := uint32(0); j < factor*2; j++ {
			sum += audio.SampleRingBufferUnsafe[(readHeadPosition+i*factor*2+j)%size]
		}
		monoBuffer = append(monoBuffer, float64(sum)/float64(factor*2))
	}
	readHeadPosition = (readHeadPosition + count*factor*2) % size
	tracker.Write(monoBuffer)

	bpm, sinceBeat, ok := tracker.Estimate()
	if ok {
		isSafeToInterpolateBPMAndTiming.Lock()
		defer isSafeToInterpolateBPMAndTiming.Unlock()
		CurrentBPM = bpm
		Confidence = tracker.Confidence()
		CurrentBeatTime = timeAtDump.Add(-time.Duration(sinceBeat * float64(time.Second)))
	}
}
