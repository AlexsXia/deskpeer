package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"os/exec"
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
	if !strings.Contains(av1Dav1d, "-c:v libdav1d -f ivf") {
		t.Fatalf("videoDecoderArgsForCodec(AV1, true) = %s, want -c:v libdav1d before -f ivf", av1Dav1d)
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
	hw := strings.Join(videoDecoderArgsForCodecWithHardware(protocol.VideoCodecAV1, true, "d3d11va"), " ")
	for _, want := range []string{"-threads 1", "-hwaccel d3d11va", "-hwaccel_output_format d3d11", "-c:v av1", "hwdownload,format=nv12,format=yuv420p"} {
		if !strings.Contains(hw, want) {
			t.Fatalf("hardware AV1 args missing %q: %s", want, hw)
		}
	}
	if strings.Contains(hw, "libdav1d") {
		t.Fatalf("hardware AV1 args unexpectedly use libdav1d: %s", hw)
	}
	vt := strings.Join(videoDecoderArgsForCodecWithHardware(protocol.VideoCodecAV1, true, "videotoolbox"), " ")
	if !strings.Contains(vt, "-hwaccel videotoolbox -hwaccel_output_format videotoolbox_vld") {
		t.Fatalf("VideoToolbox AV1 args must use videotoolbox_vld output format: %s", vt)
	}
	dxva := strings.Join(videoDecoderArgsForCodecWithHardware(protocol.VideoCodecVP9, true, "dxva2"), " ")
	if !strings.Contains(dxva, "-hwaccel dxva2 -hwaccel_output_format dxva2_vld") {
		t.Fatalf("DXVA2 VP9 args must use dxva2_vld output format: %s", dxva)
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
