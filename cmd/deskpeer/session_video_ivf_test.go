package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/mediaexec"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/videostream"
)

func TestVideoIVFWriterUsesIVFTimebase(t *testing.T) {
	var buffer bytes.Buffer
	writer, err := newVideoIVFWriter(&buffer, protocol.VideoCodecVP9, 1280, 720)
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	header := buffer.Bytes()
	if len(header) < 32 || string(header[8:12]) != "VP90" {
		t.Fatalf("unexpected IVF header: %x", header)
	}
	if got := binary.LittleEndian.Uint32(header[16:20]); got != 90000 {
		t.Fatalf("timebase denominator = %d, want 90000", got)
	}
	if got := binary.LittleEndian.Uint32(header[20:24]); got != 1 {
		t.Fatalf("timebase numerator = %d, want 1", got)
	}
}

func TestVideoIVFWriterPreservesRTPPTS(t *testing.T) {
	var buffer bytes.Buffer
	writer, err := newVideoIVFWriter(&buffer, protocol.VideoCodecVP8, 320, 240)
	if err != nil {
		t.Fatal(err)
	}
	packetizer, err := videostream.NewPacketizer(protocol.VideoCodecVP8, 30)
	if err != nil {
		t.Fatal(err)
	}
	frame := []byte{0x10, 0x00, 0x00, 0x9d, 0x01, 0x2a, 0x40, 0x01}
	for i := 0; i < 2; i++ {
		for _, packet := range packetizer.Packetize(frame) {
			if err := writer.WriteRTP(packet); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	data := buffer.Bytes()
	offset := 32
	var pts []uint64
	for i := 0; i < 2; i++ {
		if offset+12 > len(data) {
			t.Fatalf("truncated IVF frame %d", i)
		}
		size := int(binary.LittleEndian.Uint32(data[offset : offset+4]))
		pts = append(pts, binary.LittleEndian.Uint64(data[offset+4:offset+12]))
		offset += 12 + size
	}
	if len(pts) != 2 || pts[0] != 0 || pts[1] != 3000 {
		t.Fatalf("IVF PTS = %v, want [0 3000]", pts)
	}
}

func TestVideoDecoderArgsUsePassthroughMode(t *testing.T) {
	joined := strings.Join(videoDecoderArgs(), " ")
	for _, want := range []string{"-probesize 32768", "-analyzeduration 0", "-fps_mode passthrough"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("videoDecoderArgs() = %s, missing %q", joined, want)
		}
	}
	for _, unwanted := range []string{"-fflags", "nobuffer", "-vsync"} {
		if strings.Contains(joined, unwanted) {
			t.Fatalf("videoDecoderArgs() = %s, unexpectedly contains %q", joined, unwanted)
		}
	}
	if !strings.Contains(joined, "-threads ") {
		t.Fatalf("videoDecoderArgs() = %s, missing -threads", joined)
	}

	av1Dav1d := strings.Join(videoDecoderArgsForCodec(protocol.VideoCodecAV1, true), " ")
	if !strings.Contains(av1Dav1d, "-c:v libdav1d -max_frame_delay 1 -f ivf") {
		t.Fatalf("videoDecoderArgsForCodec(AV1, true) = %s, want -c:v libdav1d -max_frame_delay 1 before -f ivf", av1Dav1d)
	}
	if !strings.Contains(av1Dav1d, "-flush_packets 1") {
		t.Fatalf("SW decoder args missing -flush_packets 1: %s", av1Dav1d)
	}
	vp9 := strings.Join(videoDecoderArgsForCodec(protocol.VideoCodecVP9, true), " ")
	if strings.Contains(vp9, "libdav1d") {
		t.Fatalf("videoDecoderArgsForCodec(VP9, true) unexpectedly contains libdav1d: %s", vp9)
	}
	if !strings.Contains(vp9, "-thread_type slice") {
		t.Fatalf("VP9 software decoder args missing -thread_type slice: %s", vp9)
	}
	vp8 := strings.Join(videoDecoderArgsForCodec(protocol.VideoCodecVP8, false), " ")
	if !strings.Contains(vp8, "-thread_type slice") {
		t.Fatalf("VP8 software decoder args missing -thread_type slice: %s", vp8)
	}
	hw := strings.Join(videoDecoderArgsForCodecWithHardware(protocol.VideoCodecAV1, true, "d3d11va", 1920, 1080), " ")
	for _, want := range []string{"-threads 1", "-hwaccel d3d11va", "-hwaccel_output_format d3d11", "-c:v av1", "-vf hwdownload,format=nv12,scale=1920:1080:flags=fast_bilinear", "-threads 1 -flush_packets 1 -f rawvideo -pix_fmt nv12"} {
		if !strings.Contains(hw, want) {
			t.Fatalf("hardware AV1 args missing %q: %s", want, hw)
		}
	}
	for _, unwanted := range []string{"format=yuv420p", "yuv4mpegpipe", "-fflags", "nobuffer", "libdav1d"} {
		if strings.Contains(hw, unwanted) {
			t.Fatalf("hardware AV1 args unexpectedly contain %q: %s", unwanted, hw)
		}
	}
	vt := strings.Join(videoDecoderArgsForCodecWithHardware(protocol.VideoCodecAV1, true, "videotoolbox", 1280, 720), " ")
	if !strings.Contains(vt, "-hwaccel videotoolbox -hwaccel_output_format videotoolbox_vld") || !strings.Contains(vt, "hwdownload,format=nv12,scale=1280:720:flags=fast_bilinear") {
		t.Fatalf("VideoToolbox AV1 args mismatch: %s", vt)
	}
	dxva := strings.Join(videoDecoderArgsForCodecWithHardware(protocol.VideoCodecVP9, true, "dxva2", 0, 0), " ")
	if !strings.Contains(dxva, "-hwaccel dxva2 -hwaccel_output_format dxva2_vld") || !strings.Contains(dxva, "-vf hwdownload,format=nv12 ") {
		t.Fatalf("DXVA2 VP9 args mismatch: %s", dxva)
	}

	// Hardware decode safely falls back to Y4M when FFmpeg lacks rawvideo muxer/encoder.
	hwFallback := strings.Join(videoDecoderArgsForOptions(videoDecoderOptions{
		Codec:          protocol.VideoCodecAV1,
		UseLibdav1d:    true,
		HardwareDevice: "d3d11va",
		Width:          1920,
		Height:         1080,
		UseRawVideo:    false,
	}), " ")
	for _, want := range []string{"-hwaccel d3d11va", "-vf hwdownload,format=nv12,format=yuv420p", "-strict -1 -flush_packets 1 -f yuv4mpegpipe pipe:1"} {
		if !strings.Contains(hwFallback, want) {
			t.Fatalf("HW Y4M fallback args missing %q: %s", want, hwFallback)
		}
	}
	if strings.Contains(hwFallback, "rawvideo") {
		t.Fatalf("HW Y4M fallback args unexpectedly contain rawvideo: %s", hwFallback)
	}

	// Software 4:4:4 with rawvideo uses flags=bilinear:in_color_matrix=bt709 + output -threads 1.
	sw444 := strings.Join(videoDecoderArgsForOptions(videoDecoderOptions{
		Codec:       protocol.VideoCodecVP9,
		Width:       2560,
		Height:      1440,
		Chroma444:   true,
		UseRawVideo: true,
	}), " ")
	for _, want := range []string{
		"-thread_type slice",
		"-vf scale=2560:1440:flags=bilinear:in_color_matrix=bt709,format=rgba",
		"-threads 1 -flush_packets 1 -f rawvideo -pix_fmt rgba pipe:1",
	} {
		if !strings.Contains(sw444, want) {
			t.Fatalf("SW 4:4:4 RGBA args missing %q: %s", want, sw444)
		}
	}
	if strings.Contains(sw444, "yuv4mpegpipe") {
		t.Fatalf("SW 4:4:4 RGBA args unexpectedly contain yuv4mpegpipe: %s", sw444)
	}

	// Software 4:4:4 without rawvideo falls back cleanly to Y4M.
	sw444Fallback := strings.Join(videoDecoderArgsForOptions(videoDecoderOptions{
		Codec:       protocol.VideoCodecVP9,
		Width:       2560,
		Height:      1440,
		Chroma444:   true,
		UseRawVideo: false,
	}), " ")
	if !strings.Contains(sw444Fallback, "-f yuv4mpegpipe pipe:1") || strings.Contains(sw444Fallback, "rawvideo") {
		t.Fatalf("SW 4:4:4 Y4M fallback args mismatch: %s", sw444Fallback)
	}
}

func TestVideoDecoderDoesNotDuplicateFramesWith90kIVFTimebase(t *testing.T) {
	ffmpeg, err := mediaexec.FindFFmpeg()
	if err != nil {
		t.Skipf("ffmpeg not available: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	encCmd := exec.CommandContext(ctx, ffmpeg,
		"-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc2=size=1920x1080:rate=30",
		"-frames:v", "5", "-c:v", "libvpx", "-b:v", "8000000", "-f", "ivf", "pipe:1",
	)
	encoded, err := encCmd.Output()
	if err != nil {
		t.Fatalf("encode 1080p IVF: %v", err)
	}

	var frames [][]byte
	for offset := 32; offset+12 <= len(encoded); {
		size := int(binary.LittleEndian.Uint32(encoded[offset : offset+4]))
		offset += 12
		if offset+size > len(encoded) {
			t.Fatalf("truncated encoded IVF frame")
		}
		frames = append(frames, encoded[offset:offset+size])
		offset += size
	}
	if len(frames) != 5 {
		t.Fatalf("encoded frame count = %d, want 5", len(frames))
	}

	header := make([]byte, 32)
	copy(header[0:4], "DKIF")
	binary.LittleEndian.PutUint16(header[6:8], 32)
	copy(header[8:12], "VP80")
	binary.LittleEndian.PutUint16(header[12:14], 1920)
	binary.LittleEndian.PutUint16(header[14:16], 1080)
	binary.LittleEndian.PutUint32(header[16:20], 90000)
	binary.LittleEndian.PutUint32(header[20:24], 1)
	binary.LittleEndian.PutUint32(header[24:28], 900)

	decCmd := exec.CommandContext(ctx, ffmpeg, videoDecoderArgs()...)
	stdin, err := decCmd.StdinPipe()
	if err != nil {
		t.Fatalf("StdinPipe: %v", err)
	}
	stdout, err := decCmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	var stderr bytes.Buffer
	decCmd.Stderr = &stderr
	if err := decCmd.Start(); err != nil {
		t.Fatalf("start ffmpeg decoder: %v", err)
	}

	ptsValues := []uint64{1000000, 1003000, 1183000, 1186000, 1189000}
	writeErrCh := make(chan error, 1)
	go func() {
		defer stdin.Close()
		if _, err := stdin.Write(header); err != nil {
			writeErrCh <- err
			return
		}
		var frameHdr [12]byte
		for i, frame := range frames {
			binary.LittleEndian.PutUint32(frameHdr[0:4], uint32(len(frame)))
			binary.LittleEndian.PutUint64(frameHdr[4:12], ptsValues[i])
			if _, err := stdin.Write(frameHdr[:]); err != nil {
				writeErrCh <- err
				return
			}
			if _, err := stdin.Write(frame); err != nil {
				writeErrCh <- err
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		writeErrCh <- nil
	}()

	reader := bufio.NewReaderSize(stdout, 1<<20)
	y4mHeader, err := reader.ReadString('\n')
	if err != nil {
		_ = decCmd.Process.Kill()
		t.Fatalf("read Y4M header: %v (stderr=%s)", err, strings.TrimSpace(stderr.String()))
	}
	width, height, err := parseY4MHeader(y4mHeader)
	if err != nil {
		_ = decCmd.Process.Kill()
		t.Fatalf("parseY4MHeader: %v", err)
	}
	frameSize := width*height + 2*((width+1)/2)*((height+1)/2)
	buf := make([]byte, frameSize)
	decoded := 0
	for {
		line, err := reader.ReadString('\n')
		if err == io.EOF {
			break
		}
		if err != nil {
			_ = decCmd.Process.Kill()
			t.Fatalf("read Y4M frame header: %v", err)
		}
		if strings.TrimSpace(line) != "FRAME" {
			_ = decCmd.Process.Kill()
			t.Fatalf("unexpected Y4M marker %q", line)
		}
		if _, err := io.ReadFull(reader, buf); err != nil {
			_ = decCmd.Process.Kill()
			t.Fatalf("read Y4M frame payload: %v", err)
		}
		decoded++
		if decoded >= 20 {
			_ = decCmd.Process.Kill()
			t.Fatalf("FFmpeg duplicated frames under 90kHz IVF timebase: decoded >= %d frames, want 5", decoded)
		}
	}

	if err := <-writeErrCh; err != nil {
		t.Fatalf("stdin write failed: %v", err)
	}
	if err := decCmd.Wait(); err != nil {
		t.Fatalf("ffmpeg Wait: %v (stderr=%s)", err, strings.TrimSpace(stderr.String()))
	}
	if decoded != 5 {
		t.Fatalf("decoded frame count = %d, want 5 (stderr=%s)", decoded, strings.TrimSpace(stderr.String()))
	}
}

func TestInterleaveChromaNV12HandlesAlignedAndTailBytes(t *testing.T) {
	u := []byte{1, 2, 3, 4, 5, 6}
	v := []byte{10, 20, 30, 40, 50, 60}
	dst := make([]byte, len(u)*2)
	interleaveChromaNV12(dst, u, v)
	want := []byte{1, 10, 2, 20, 3, 30, 4, 40, 5, 50, 6, 60}
	if !bytes.Equal(dst, want) {
		t.Fatalf("interleaveChromaNV12 = %v, want %v", dst, want)
	}
}

func TestConvertYUV444ToRGBAParallelMatchesScalar(t *testing.T) {
	const (
		width  = 1280
		height = 720
		pixels = width * height
	)
	yPlane := make([]byte, pixels)
	uPlane := make([]byte, pixels)
	vPlane := make([]byte, pixels)
	for i := 0; i < pixels; i++ {
		yPlane[i] = byte((i*37 + 17) & 0xff)
		uPlane[i] = byte((i*53 + 91) & 0xff)
		vPlane[i] = byte((i*71 + 193) & 0xff)
	}
	for _, fullRange := range []bool{false, true} {
		got := make([]byte, pixels*4)
		want := make([]byte, pixels*4)
		convertYUV444ToRGBA(got, yPlane, uPlane, vPlane, width, height, fullRange)
		convertYUV444RangeToRGBA(want, yPlane, uPlane, vPlane, 0, pixels, fullRange)
		if !bytes.Equal(got, want) {
			t.Fatalf("parallel convertYUV444ToRGBA (fullRange=%v) differed from scalar output", fullRange)
		}
	}
}

func TestHardwareRawNV12ScaleGuardSurvivesOldResolutionKeyframe(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("videotoolbox hardware decode test runs on macOS")
	}
	ffmpeg, err := mediaexec.FindFFmpeg()
	if err != nil {
		t.Skipf("ffmpeg not available: %v", err)
	}
	hwDev, ok := desktopHardwareDecodeDevice(protocol.VideoCodecVP9)
	if !ok || hwDev != "videotoolbox" {
		t.Skipf("videotoolbox VP9 hardware decode unavailable on this host (%q, %v)", hwDev, ok)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	encodeVP9Frames := func(size string, count int) [][]byte {
		t.Helper()
		cmd := exec.CommandContext(ctx, ffmpeg,
			"-hide_banner", "-loglevel", "error",
			"-f", "lavfi", "-i", "testsrc2=size="+size+":rate=30",
			"-frames:v", "1", "-c:v", "libvpx-vp9", "-deadline", "realtime", "-cpu-used", "8",
			"-g", "1", "-f", "ivf", "pipe:1",
		)
		if count > 1 {
			cmd = exec.CommandContext(ctx, ffmpeg,
				"-hide_banner", "-loglevel", "error",
				"-f", "lavfi", "-i", "testsrc2=size="+size+":rate=30",
				"-frames:v", "2", "-c:v", "libvpx-vp9", "-deadline", "realtime", "-cpu-used", "8",
				"-g", "1", "-f", "ivf", "pipe:1",
			)
		}
		raw, err := cmd.Output()
		if err != nil {
			t.Fatalf("encode %s VP9 IVF: %v", size, err)
		}
		var frames [][]byte
		for off := 32; off+12 <= len(raw); {
			sz := int(binary.LittleEndian.Uint32(raw[off : off+4]))
			off += 12
			if off+sz > len(raw) {
				t.Fatalf("truncated IVF frame for %s", size)
			}
			frames = append(frames, raw[off:off+sz])
			off += sz
		}
		if len(frames) != count {
			t.Fatalf("encoded %s frames = %d, want %d", size, len(frames), count)
		}
		return frames
	}

	// Build a single 1280x720 IVF stream whose first frame is a stale 1920x1080
	// keyframe followed by two 1280x720 keyframes (reproducing mid-switch RTP race).
	stale1080p := encodeVP9Frames("1920x1080", 1)
	target720p := encodeVP9Frames("1280x720", 2)
	allFrames := append(stale1080p, target720p...)

	var ivfBuf bytes.Buffer
	hdr := make([]byte, 32)
	copy(hdr[0:4], "DKIF")
	binary.LittleEndian.PutUint16(hdr[6:8], 32)
	copy(hdr[8:12], "VP90")
	binary.LittleEndian.PutUint16(hdr[12:14], 1280)
	binary.LittleEndian.PutUint16(hdr[14:16], 720)
	binary.LittleEndian.PutUint32(hdr[16:20], 90000)
	binary.LittleEndian.PutUint32(hdr[20:24], 1)
	binary.LittleEndian.PutUint32(hdr[24:28], uint32(len(allFrames)))
	ivfBuf.Write(hdr)
	var fhdr [12]byte
	for i, f := range allFrames {
		binary.LittleEndian.PutUint32(fhdr[0:4], uint32(len(f)))
		binary.LittleEndian.PutUint64(fhdr[4:12], uint64(i*3000))
		ivfBuf.Write(fhdr[:])
		ivfBuf.Write(f)
	}

	args := videoDecoderArgsForCodecWithHardware(protocol.VideoCodecVP9, true, "videotoolbox", 1280, 720)
	decCmd := exec.CommandContext(ctx, ffmpeg, args...)
	decCmd.Stdin = bytes.NewReader(ivfBuf.Bytes())
	stdout, err := decCmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	var stderr bytes.Buffer
	decCmd.Stderr = &stderr
	if err := decCmd.Start(); err != nil {
		t.Fatalf("start ffmpeg HW decoder: %v", err)
	}

	cs := &controllerSession{
		videoFrames: make(chan *decodedVideoFrame, 4),
		videoFree:   make(chan []byte, 4),
	}
	readErr := cs.readRawNV12Frames(ctx, stdout, 1280, 720)
	waitErr := decCmd.Wait()
	if readErr != nil {
		t.Fatalf("readRawNV12Frames failed on mixed-resolution HW stream: %v (stderr=%s)", readErr, strings.TrimSpace(stderr.String()))
	}
	if waitErr != nil {
		t.Fatalf("ffmpeg HW decoder Wait failed: %v (stderr=%s)", waitErr, strings.TrimSpace(stderr.String()))
	}

	const wantFrameBytes = 1280 * 720 * 3 / 2
	gotFrames := 0
	for {
		select {
		case f := <-cs.videoFrames:
			gotFrames++
			if f.image == nil || f.image.Width != 1280 || f.image.Height != 720 || len(f.buffer) != wantFrameBytes {
				t.Fatalf("decoded frame %d mismatch: img=%+v len=%d want %d", gotFrames, f.image, len(f.buffer), wantFrameBytes)
			}
		default:
			goto done
		}
	}
done:
	if gotFrames != 3 {
		t.Fatalf("decoded HW NV12 frames = %d, want 3 (exact alignment across 1080p->720p switch)", gotFrames)
	}
}

func TestSoftwareRawRGBA444ScaleGuardSurvivesOldResolutionKeyframe(t *testing.T) {
	ffmpeg, err := mediaexec.FindFFmpeg()
	if err != nil {
		t.Skipf("ffmpeg not available: %v", err)
	}
	if !desktopSupportsRawVideo() {
		t.Skip("local ffmpeg lacks rawvideo muxer/encoder")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	encodeVP9444Frames := func(size string, count int) [][]byte {
		t.Helper()
		cmd := exec.CommandContext(ctx, ffmpeg,
			"-hide_banner", "-loglevel", "error",
			"-f", "lavfi", "-i", "testsrc2=size="+size+":rate=30",
			"-frames:v", fmt.Sprintf("%d", count),
			"-vf", "scale="+strings.ReplaceAll(size, "x", ":")+":flags=bilinear:out_color_matrix=bt709,format=yuv444p",
			"-c:v", "libvpx-vp9", "-profile:v", "1", "-pix_fmt", "yuv444p",
			"-deadline", "realtime", "-cpu-used", "8", "-g", "1",
			"-f", "ivf", "pipe:1",
		)
		raw, err := cmd.Output()
		if err != nil {
			t.Fatalf("encode %s VP9 4:4:4 IVF: %v", size, err)
		}
		var frames [][]byte
		for off := 32; off+12 <= len(raw); {
			sz := int(binary.LittleEndian.Uint32(raw[off : off+4]))
			off += 12
			if off+sz > len(raw) {
				t.Fatalf("truncated IVF frame for %s", size)
			}
			frames = append(frames, raw[off:off+sz])
			off += sz
		}
		if len(frames) != count {
			t.Fatalf("encoded %s 4:4:4 frames = %d, want %d", size, len(frames), count)
		}
		return frames
	}

	allFrames := append(encodeVP9444Frames("1920x1080", 1), encodeVP9444Frames("1280x720", 2)...)
	var ivfBuf bytes.Buffer
	hdr := make([]byte, 32)
	copy(hdr[0:4], "DKIF")
	binary.LittleEndian.PutUint16(hdr[6:8], 32)
	copy(hdr[8:12], "VP90")
	binary.LittleEndian.PutUint16(hdr[12:14], 1280)
	binary.LittleEndian.PutUint16(hdr[14:16], 720)
	binary.LittleEndian.PutUint32(hdr[16:20], 90000)
	binary.LittleEndian.PutUint32(hdr[20:24], 1)
	binary.LittleEndian.PutUint32(hdr[24:28], uint32(len(allFrames)))
	ivfBuf.Write(hdr)
	var fhdr [12]byte
	for i, f := range allFrames {
		binary.LittleEndian.PutUint32(fhdr[0:4], uint32(len(f)))
		binary.LittleEndian.PutUint64(fhdr[4:12], uint64(i*3000))
		ivfBuf.Write(fhdr[:])
		ivfBuf.Write(f)
	}

	args := videoDecoderArgsForOptions(videoDecoderOptions{
		Codec:       protocol.VideoCodecVP9,
		Width:       1280,
		Height:      720,
		Chroma444:   true,
		UseRawVideo: true,
	})
	decCmd := exec.CommandContext(ctx, ffmpeg, args...)
	decCmd.Stdin = bytes.NewReader(ivfBuf.Bytes())
	stdout, err := decCmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	var stderr bytes.Buffer
	decCmd.Stderr = &stderr
	if err := decCmd.Start(); err != nil {
		t.Fatalf("start ffmpeg 4:4:4 RGBA decoder: %v", err)
	}

	cs := &controllerSession{
		videoFrames: make(chan *decodedVideoFrame, 4),
		videoFree:   make(chan []byte, 4),
	}
	readErr := cs.readRawRGBAFrames(ctx, stdout, 1280, 720)
	waitErr := decCmd.Wait()
	if readErr != nil || waitErr != nil {
		t.Fatalf("readRawRGBAFrames failed: read=%v wait=%v stderr=%s", readErr, waitErr, strings.TrimSpace(stderr.String()))
	}

	const wantFrameBytes = 1280 * 720 * 4
	gotFrames := 0
	for {
		select {
		case f := <-cs.videoFrames:
			gotFrames++
			if f.rgba == nil || f.rgba.Rect.Dx() != 1280 || f.rgba.Rect.Dy() != 720 || len(f.buffer) != wantFrameBytes || f.rgba.Pix[3] != 255 {
				t.Fatalf("decoded RGBA frame %d mismatch: rgba=%+v len=%d want %d", gotFrames, f.rgba != nil, len(f.buffer), wantFrameBytes)
			}
		default:
			goto done
		}
	}
done:
	if gotFrames != 3 {
		t.Fatalf("decoded SW 4:4:4 RGBA frames = %d, want 3", gotFrames)
	}
}

func TestSoftwareRawRGBA444PreservesExactWhiteAndGrayColor(t *testing.T) {
	ffmpeg, err := mediaexec.FindFFmpeg()
	if err != nil {
		t.Skipf("ffmpeg not available: %v", err)
	}
	if !desktopSupportsRawVideo() {
		t.Skip("local ffmpeg lacks rawvideo muxer/encoder")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	const width, height = 64, 64
	for _, tc := range []struct {
		name    string
		r, g, b byte
	}{
		{"white", 255, 255, 255},
		{"mid_gray", 128, 128, 128},
	} {
		bgra := make([]byte, width*height*4)
		for i := 0; i < len(bgra); i += 4 {
			bgra[i], bgra[i+1], bgra[i+2], bgra[i+3] = tc.b, tc.g, tc.r, 255
		}
		encCmd := exec.CommandContext(ctx, ffmpeg,
			"-hide_banner", "-loglevel", "error",
			"-f", "rawvideo", "-pix_fmt", "bgra", "-s", fmt.Sprintf("%dx%d", width, height), "-r", "30", "-i", "pipe:0",
			"-frames:v", "1",
			"-vf", fmt.Sprintf("scale=%d:%d:flags=bilinear:out_color_matrix=bt709,format=yuv444p", width, height),
			"-c:v", "libvpx-vp9", "-profile:v", "1", "-pix_fmt", "yuv444p",
			"-lossless", "1", "-f", "ivf", "pipe:1",
		)
		encCmd.Stdin = bytes.NewReader(bgra)
		ivf, err := encCmd.Output()
		if err != nil {
			t.Fatalf("encode %s VP9 4:4:4 IVF: %v", tc.name, err)
		}

		args := videoDecoderArgsForOptions(videoDecoderOptions{
			Codec:       protocol.VideoCodecVP9,
			Width:       width,
			Height:      height,
			Chroma444:   true,
			UseRawVideo: true,
		})
		decCmd := exec.CommandContext(ctx, ffmpeg, args...)
		decCmd.Stdin = bytes.NewReader(ivf)
		stdout, err := decCmd.StdoutPipe()
		if err != nil {
			t.Fatalf("StdoutPipe: %v", err)
		}
		var stderr bytes.Buffer
		decCmd.Stderr = &stderr
		if err := decCmd.Start(); err != nil {
			t.Fatalf("start %s decoder: %v", tc.name, err)
		}
		cs := &controllerSession{videoFrames: make(chan *decodedVideoFrame, 2), videoFree: make(chan []byte, 2)}
		if err := cs.readRawRGBAFrames(ctx, stdout, width, height); err != nil {
			t.Fatalf("readRawRGBAFrames(%s): %v (stderr=%s)", tc.name, err, strings.TrimSpace(stderr.String()))
		}
		if err := decCmd.Wait(); err != nil {
			t.Fatalf("decoder Wait(%s): %v (stderr=%s)", tc.name, err, strings.TrimSpace(stderr.String()))
		}
		frame := <-cs.videoFrames
		if frame == nil || frame.rgba == nil || len(frame.rgba.Pix) < 4 {
			t.Fatalf("%s: missing decoded RGBA frame", tc.name)
		}
		gotR, gotG, gotB, gotA := frame.rgba.Pix[0], frame.rgba.Pix[1], frame.rgba.Pix[2], frame.rgba.Pix[3]
		if gotR != tc.r || gotG != tc.g || gotB != tc.b || gotA != 255 {
			t.Fatalf("%s decoded RGBA = (%d,%d,%d,%d), want exact (%d,%d,%d,255)", tc.name, gotR, gotG, gotB, gotA, tc.r, tc.g, tc.b)
		}
	}
}

func TestRawVideoDecoderFlushesEachFrameBeforeNextFrameArrives(t *testing.T) {
	ffmpeg, err := mediaexec.FindFFmpeg()
	if err != nil {
		t.Skipf("ffmpeg not available: %v", err)
	}
	if !desktopSupportsRawVideo() {
		t.Skip("local ffmpeg lacks rawvideo muxer/encoder")
	}

	const width, height = 320, 180
	encodeKeyframes := func(ctx context.Context, pixFmt string, profile string, count int) [][]byte {
		t.Helper()
		args := []string{
			"-hide_banner", "-loglevel", "error",
			"-f", "lavfi", "-i", fmt.Sprintf("testsrc2=size=%dx%d:rate=60", width, height),
			"-frames:v", fmt.Sprintf("%d", count),
			"-c:v", "libvpx-vp9", "-pix_fmt", pixFmt,
			"-deadline", "realtime", "-cpu-used", "8", "-g", "1",
		}
		if profile != "" {
			args = append(args, "-profile:v", profile)
		}
		args = append(args, "-f", "ivf", "pipe:1")
		raw, err := exec.CommandContext(ctx, ffmpeg, args...).Output()
		if err != nil {
			t.Fatalf("encode %s IVF: %v", pixFmt, err)
		}
		var frames [][]byte
		for off := 32; off+12 <= len(raw); {
			sz := int(binary.LittleEndian.Uint32(raw[off : off+4]))
			off += 12
			frames = append(frames, raw[off:off+sz])
			off += sz
		}
		if len(frames) != count {
			t.Fatalf("encoded %d frames, want %d", len(frames), count)
		}
		return frames
	}

	verifyZeroTrappedFrames := func(t *testing.T, opts videoDecoderOptions, frames [][]byte, frameBytes int) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, ffmpeg, videoDecoderArgsForOptions(opts)...)
		stdin, err := cmd.StdinPipe()
		if err != nil {
			t.Fatalf("StdinPipe: %v", err)
		}
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatalf("StdoutPipe: %v", err)
		}
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			t.Fatalf("start ffmpeg: %v", err)
		}
		defer func() {
			_ = stdin.Close()
			_ = cmd.Wait()
		}()

		hdr := make([]byte, 32)
		copy(hdr[0:4], "DKIF")
		binary.LittleEndian.PutUint16(hdr[6:8], 32)
		copy(hdr[8:12], "VP90")
		binary.LittleEndian.PutUint16(hdr[12:14], width)
		binary.LittleEndian.PutUint16(hdr[14:16], height)
		binary.LittleEndian.PutUint32(hdr[16:20], 90000)
		binary.LittleEndian.PutUint32(hdr[20:24], 1)
		if _, err := stdin.Write(hdr); err != nil {
			t.Fatalf("write IVF header: %v", err)
		}

		readDone := make(chan error, len(frames))
		go func() {
			buf := make([]byte, frameBytes)
			for range frames {
				if _, err := io.ReadFull(stdout, buf); err != nil {
					readDone <- err
					return
				}
				readDone <- nil
			}
		}()

		// Write all frames while KEEPING stdin OPEN (never sending EOF). Without
		// output -threads 1 on -f rawvideo, the last frame stays trapped inside
		// FFmpeg forever until stdin closes.
		var fhdr [12]byte
		for i, f := range frames {
			binary.LittleEndian.PutUint32(fhdr[0:4], uint32(len(f)))
			binary.LittleEndian.PutUint64(fhdr[4:12], uint64(i*1500))
			if _, err := stdin.Write(fhdr[:]); err != nil {
				t.Fatalf("write frame %d header: %v", i, err)
			}
			if _, err := stdin.Write(f); err != nil {
				t.Fatalf("write frame %d payload: %v", i, err)
			}
		}

		for i := range frames {
			select {
			case err := <-readDone:
				if err != nil {
					t.Fatalf("frame %d read failed pre-EOF: %v (stderr=%s)", i, err, strings.TrimSpace(stderr.String()))
				}
			case <-time.After(3 * time.Second):
				t.Fatalf("frame %d/%d trapped inside FFmpeg pre-EOF (missing output -threads 1?); stderr=%s", i+1, len(frames), strings.TrimSpace(stderr.String()))
			}
		}
	}

	t.Run("rawvideo_rgba_444", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		frames := encodeKeyframes(ctx, "yuv444p", "1", 8)
		verifyZeroTrappedFrames(t, videoDecoderOptions{
			Codec:       protocol.VideoCodecVP9,
			Width:       width,
			Height:      height,
			Chroma444:   true,
			UseRawVideo: true,
		}, frames, width*height*4)
	})

	t.Run("rawvideo_nv12_hw", func(t *testing.T) {
		hwDev, ok := desktopHardwareDecodeDevice(protocol.VideoCodecVP9)
		if !ok || hwDev == "" {
			t.Skip("no verified VP9 hardware decoder on this host")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		frames := encodeKeyframes(ctx, "yuv420p", "", 12)
		verifyZeroTrappedFrames(t, videoDecoderOptions{
			Codec:          protocol.VideoCodecVP9,
			HardwareDevice: hwDev,
			Width:          width,
			Height:         height,
			UseRawVideo:    true,
		}, frames, width*height*3/2)
	})
}
