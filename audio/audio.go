package audio

import (
	"fmt"
	"os"
	"unsafe"

	"github.com/gen2brain/malgo"
	"github.com/ztrue/tracerr"

	"xyosc/config"
	"xyosc/utils"
)

var SampleRingBufferUnsafe []float32
var SampleSizeInBytes uint32
var WriteHeadPosition uint32

const format = malgo.FormatF32

func Init() {
	SampleRingBufferUnsafe = make([]float32, int(config.Config.Buffers.RingBufferSize))
	SampleSizeInBytes = uint32(malgo.SampleSizeInBytes(format))
	WriteHeadPosition = 0
}

// writeSamples appends interleaved stereo F32 frames to the ring buffer.
func writeSamples(pSample []byte) {
	if len(pSample) < 8 {
		return
	}
	// Reinterpreting the bytes avoids decoding them one float at a time.
	samples := unsafe.Slice((*float32)(unsafe.Pointer(&pSample[0])), len(pSample)/8*2)
	head := int(WriteHeadPosition)
	for len(samples) > 0 {
		n := copy(SampleRingBufferUnsafe[head:], samples)
		samples = samples[n:]
		head = (head + n) % len(SampleRingBufferUnsafe)
	}
	WriteHeadPosition = uint32(head)
}

func Start() {
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, func(message string) {
		fmt.Printf("LOG <%v>\n", message)
	})
	utils.CheckError(tracerr.Wrap(err))
	defer func() {
		_ = ctx.Uninit()
		ctx.Free()
	}()

	// Capture devices.
	infos, err := ctx.Devices(malgo.Capture)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	overrideCaptureDeviceIndex := -1
	fmt.Println("Capture Devices")
	for i, info := range infos {
		e := "ok"
		full, err := ctx.DeviceInfo(malgo.Capture, info.ID, malgo.Shared)
		if err != nil {
			e = err.Error()
		}
		fmt.Printf("    %d: %v, %s, [%s], formats: %+v\n",
			i, info.ID, info.Name(), e, full.Formats)
		if info.Name() == config.Config.Audio.CaptureDeviceMatchName && config.Config.Audio.CaptureDeviceMatchName != "" && (config.Config.Audio.CaptureDeviceMatchSampleRate == 0 || config.Config.Audio.CaptureDeviceMatchSampleRate == int(full.Formats[0].SampleRate)) {
			overrideCaptureDeviceIndex = i
		}
	}

	deviceConfig := malgo.DefaultDeviceConfig(malgo.Capture)
	deviceConfig.Capture.Format = format
	deviceConfig.Capture.Channels = 2
	if overrideCaptureDeviceIndex != -1 {
		deviceConfig.Capture.DeviceID = infos[overrideCaptureDeviceIndex].ID.Pointer()
	} else {
		deviceConfig.Capture.DeviceID = infos[config.Config.Audio.CaptureDeviceMatchIndex].ID.Pointer()
	}
	deviceConfig.PerformanceProfile = malgo.LowLatency
	deviceConfig.SampleRate = config.Config.Audio.SampleRate
	deviceConfig.Alsa.NoMMap = 1
	deviceConfig.PeriodSizeInFrames = config.Config.Buffers.AudioCaptureBufferSize

	onRecvFrames := func(pSample2, pSample []byte, framecount uint32) {
		writeSamples(pSample)
	}
	captureCallbacks := malgo.DeviceCallbacks{
		Data: onRecvFrames,
	}
	device, err := malgo.InitDevice(ctx.Context, deviceConfig, captureCallbacks)

	utils.CheckError(tracerr.Wrap(err))

	err = device.Start()

	utils.CheckError(tracerr.Wrap(err))
	select {}
	//device.Uninit()
}
