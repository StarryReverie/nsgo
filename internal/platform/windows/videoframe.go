//go:build windows

package windows

import (
	"context"
	"errors"
	"image"
	"syscall"
	"time"
	"unsafe"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// videoFrameHost decodes core.ExtractVideoFrame's frames with Media Foundation's source reader, on the MTA thread that decodes sounds.
type videoFrameHost struct{}

func init() { driver.VideoFrameHost = videoFrameHost{} }

var (
	mfCreateURLReader        = syscall.NewLazyDLL("mfreadwrite.dll").NewProc("MFCreateSourceReaderFromURL")
	mfVideoType              = parseGUID("73646976-0000-0010-8000-00aa00389b71")
	mfRGB32Format            = parseGUID("00000016-0000-0010-8000-00aa00389b71")
	mfFrameSize              = parseGUID("1652c33d-d6b2-4012-b834-72030849a37d")
	mfMinimumDisplayAperture = parseGUID("d7388766-18fe-48c6-a177-ee894867c8c4")
	mfDefaultStride          = parseGUID("644b4e48-1e02-4516-b0eb-c01ca9d49ac6")
	mfVideoRotation          = parseGUID("c380465d-2271-428c-9b83-ecea3b4a85c1")
	mfPresentationDuration   = parseGUID("6c990d33-bb8e-477a-8598-0d5d96fcd88a")
	mfReaderVideoProcessing  = parseGUID("fb394f3d-ccf1-42ee-bbb3-f9b845d5681d")
	iidMF2DBuffer            = parseGUID("7dc9d5f9-9ed9-44ec-9bbf-0600bb589fbb")
)

const (
	mfFirstVideoStream = 0xfffffffc
	mfMediaSource      = 0xffffffff

	// Vtable indexes from mfreadwrite.h and mfobjects.h, beside audiodecode.go's.
	mfReaderNativeType       = 5
	mfReaderSetPosition      = 8
	mfReaderPresentationAttr = 12
	mfGetUINT64              = 8
	mfGetBlob                = 15
	mfSetUINT32              = 21
	mf2DBufferLock           = 3
	mf2DBufferUnlock         = 4

	vtI8  = 20
	vtUI8 = 21
)

// propVariantInt64 is a PROPVARIANT holding a 64-bit integer (VT_I8 or VT_UI8), padded to the union's largest size.
type propVariantInt64 struct {
	vt       uint16
	reserved [3]uint16
	value    int64
	_        uintptr
}

// mfVideoArea is MFVideoArea: two MFOffsets, each a fraction then a value, and a SIZE.
type mfVideoArea struct {
	xFraction uint16
	x         int16
	yFraction uint16
	y         int16
	cx, cy    int32
}

// ExtractVideoFrame decodes on the sound decoder's thread, which started Media Foundation, and waits for it or ctx.
func (videoFrameHost) ExtractVideoFrame(ctx context.Context, path string, at time.Duration, _ int) (driver.DecodedVideoFrame, error) {
	type result struct {
		frame driver.DecodedVideoFrame
		err   error
	}
	done := make(chan result, 1)
	job := func(started error) {
		if started != nil {
			done <- result{err: started}
			return
		}
		frame, err := decodeVideoFrame(ctx, path, at)
		done <- result{frame, err}
	}
	select {
	case soundDecoder() <- job:
	case <-ctx.Done():
		return driver.DecodedVideoFrame{}, ctx.Err()
	}
	select {
	case r := <-done:
		return r.frame, r.err
	case <-ctx.Done():
		return driver.DecodedVideoFrame{}, ctx.Err()
	}
}

// decodeVideoFrame reads the first RGB32 sample at or after at, which the reader's video processor converts to, and crops it to the display aperture; the stream's rotation becomes the frame's turns.
func decodeVideoFrame(ctx context.Context, path string, at time.Duration) (driver.DecodedVideoFrame, error) {
	var frame driver.DecodedVideoFrame
	if err := mfCreateURLReader.Find(); err != nil {
		return frame, driver.ErrVideoFrameUnsupported
	}
	var attributes *comObject
	if hr, _, _ := mfCreateAttributes.Call(uintptr(unsafe.Pointer(&attributes)), 1); failed(hr) || attributes == nil {
		return frame, hresultError("video frame: cannot make the reader's attributes", hr)
	}
	defer attributes.release()
	attributes.call(mfSetUINT32, uintptr(unsafe.Pointer(&mfReaderVideoProcessing)), 1)
	url, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return frame, err
	}
	var reader *comObject
	if hr, _, _ := mfCreateURLReader.Call(uintptr(unsafe.Pointer(url)), attributes.ptr(), uintptr(unsafe.Pointer(&reader))); failed(hr) || reader == nil {
		return frame, hresultError("video frame: the video cannot be opened", hr)
	}
	defer reader.release()
	reader.call(mfReaderSelectStream, mfAllStreams, 0)
	if hr := reader.call(mfReaderSelectStream, mfFirstVideoStream, 1); failed(hr) {
		return frame, driver.ErrNoVideoFrame
	}

	var length propVariantInt64
	if !failed(reader.call(mfReaderPresentationAttr, mfMediaSource, uintptr(unsafe.Pointer(&mfPresentationDuration)), uintptr(unsafe.Pointer(&length)))) {
		if length.vt == vtUI8 && length.value > 0 {
			frame.Duration = time.Duration(length.value) * 100
		}
		propVariantClear.Call(uintptr(unsafe.Pointer(&length)))
	}
	var native *comObject
	var rotation uint32
	if !failed(reader.call(mfReaderNativeType, mfFirstVideoStream, 0, uintptr(unsafe.Pointer(&native)))) && native != nil {
		native.call(mfGetUINT32, uintptr(unsafe.Pointer(&mfVideoRotation)), uintptr(unsafe.Pointer(&rotation)))
		native.release()
	}
	// MF_MT_VIDEO_ROTATION is in degrees, as Chromium maps it from the turn the picture needs clockwise.
	frame.Turns = int(rotation / 90)

	var want *comObject
	if hr, _, _ := mfCreateMediaType.Call(uintptr(unsafe.Pointer(&want))); failed(hr) || want == nil {
		return frame, hresultError("video frame: cannot make the output type", hr)
	}
	defer want.release()
	want.call(mfSetGUID, uintptr(unsafe.Pointer(&mfMajorType)), uintptr(unsafe.Pointer(&mfVideoType)))
	want.call(mfSetGUID, uintptr(unsafe.Pointer(&mfSubtype)), uintptr(unsafe.Pointer(&mfRGB32Format)))
	if hr := reader.call(mfReaderSetType, mfFirstVideoStream, 0, want.ptr()); failed(hr) {
		return frame, hresultError("video frame: the video cannot be converted to RGB", hr)
	}
	if at > 0 {
		if frame.Duration > 0 {
			at = min(at, frame.Duration-time.Millisecond)
		}
		position := propVariantInt64{vt: vtI8, value: int64(at / 100)}
		reader.call(mfReaderSetPosition, uintptr(unsafe.Pointer(&guid{})), uintptr(unsafe.Pointer(&position)))
	}

	var sample *comObject
	for sample == nil {
		if err := ctx.Err(); err != nil {
			return frame, err
		}
		var flags uint32
		hr := reader.call(mfReaderReadSample, mfFirstVideoStream, 0, 0, uintptr(unsafe.Pointer(&flags)), 0, uintptr(unsafe.Pointer(&sample)))
		if failed(hr) || flags&mfReaderError != 0 {
			sample.release()
			return frame, hresultError("video frame: the video cannot be decoded", hr)
		}
		if sample == nil && flags&mfReaderEnd != 0 {
			return frame, driver.ErrNoVideoFrame
		}
	}
	defer sample.release()

	var current *comObject
	if hr := reader.call(mfReaderCurrentType, mfFirstVideoStream, uintptr(unsafe.Pointer(&current))); failed(hr) || current == nil {
		return frame, hresultError("video frame: the output type is unknown", hr)
	}
	defer current.release()
	var size uint64
	if hr := current.call(mfGetUINT64, uintptr(unsafe.Pointer(&mfFrameSize)), uintptr(unsafe.Pointer(&size))); failed(hr) {
		return frame, hresultError("video frame: the frame size is unknown", hr)
	}
	coded := image.Rect(0, 0, int(size>>32), int(uint32(size)))
	if coded.Empty() {
		return frame, driver.ErrNoVideoFrame
	}
	// Decoders pad frames to whole macroblocks, 1080 rows to 1088; the display aperture is the picture.
	picture := coded
	var area mfVideoArea
	var areaSize uint32
	if !failed(current.call(mfGetBlob, uintptr(unsafe.Pointer(&mfMinimumDisplayAperture)), uintptr(unsafe.Pointer(&area)), unsafe.Sizeof(area), uintptr(unsafe.Pointer(&areaSize)))) && areaSize == uint32(unsafe.Sizeof(area)) {
		if r := image.Rect(int(area.x), int(area.y), int(area.x)+int(area.cx), int(area.y)+int(area.cy)); !r.Empty() && r.In(coded) {
			picture = r
		}
	}

	var buffer *comObject
	if hr := sample.call(mfSampleBuffer, uintptr(unsafe.Pointer(&buffer))); failed(hr) || buffer == nil {
		return frame, hresultError("video frame: the frame has no buffer", hr)
	}
	defer buffer.release()
	scan0, pitch, unlock, err := lockVideoFrame(buffer, current, coded)
	if err != nil {
		return frame, err
	}
	defer unlock()
	w, h := picture.Dx(), picture.Dy()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		row := unsafe.Slice((*byte)(unsafe.Add(scan0, (picture.Min.Y+y)*pitch+picture.Min.X*4)), w*4)
		out := img.Pix[y*img.Stride:]
		for x := 0; x < w*4; x += 4 {
			out[x], out[x+1], out[x+2], out[x+3] = row[x+2], row[x+1], row[x], 0xff
		}
	}
	frame.Image = img
	frame.Width, frame.Height = w, h
	if frame.Turns%2 == 1 {
		frame.Width, frame.Height = h, w
	}
	return frame, nil
}

// lockVideoFrame locks an RGB32 buffer of coded's size and returns its top row, the bytes from one row to the next, which are negative bottom up, and what unlocks it. A 2D buffer says where its top row is; a contiguous one follows the type's default stride.
func lockVideoFrame(buffer, mediaType *comObject, coded image.Rectangle) (unsafe.Pointer, int, func(), error) {
	if buffer2D := buffer.query(&iidMF2DBuffer); buffer2D != nil {
		var scan0 unsafe.Pointer
		var pitch int32
		if !failed(buffer2D.call(mf2DBufferLock, uintptr(unsafe.Pointer(&scan0)), uintptr(unsafe.Pointer(&pitch)))) && scan0 != nil {
			return scan0, int(pitch), func() { buffer2D.call(mf2DBufferUnlock); buffer2D.release() }, nil
		}
		buffer2D.release()
	}
	stride := int32(coded.Dx() * 4)
	var given uint32
	if !failed(mediaType.call(mfGetUINT32, uintptr(unsafe.Pointer(&mfDefaultStride)), uintptr(unsafe.Pointer(&given)))) && given != 0 {
		stride = int32(given)
	}
	var data unsafe.Pointer
	var length uint32
	if hr := buffer.call(mfBufferLock, uintptr(unsafe.Pointer(&data)), 0, uintptr(unsafe.Pointer(&length))); failed(hr) || data == nil {
		return nil, 0, nil, hresultError("video frame: the frame cannot be read", hr)
	}
	unlock := func() { buffer.call(mfBufferUnlock) }
	rowBytes := int(max(stride, -stride))
	if rowBytes < coded.Dx()*4 || int(length) < rowBytes*coded.Dy() {
		unlock()
		return nil, 0, nil, errors.New("video frame: the frame buffer is shorter than its size")
	}
	if stride < 0 {
		data = unsafe.Add(data, (coded.Dy()-1)*rowBytes)
	}
	return data, int(stride), unlock, nil
}
