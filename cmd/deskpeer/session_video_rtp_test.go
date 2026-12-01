package main

import (
	"bytes"
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestParseY4MHeader(t *testing.T) {
	width, height, err := parseY4MHeader("YUV4MPEG2 W1920 H1080 F60:1 Ip A1:1 C420mpeg2 XYSCSS=420MPEG2\n")
	if err != nil {
		t.Fatal(err)
	}
	if width != 1920 || height != 1080 {
		t.Fatalf("size = %dx%d", width, height)
	}
}

func TestReadY4MFramesQueuesNV12Frame(t *testing.T) {
	cs := &controllerSession{videoFrames: make(chan *decodedVideoFrame, 1), videoFree: make(chan []byte, 3)}
	var data bytes.Buffer
	data.WriteString("YUV4MPEG2 W2 H2 F30:1 Ip A1:1 C420mpeg2\nFRAME\n")
	data.Write([]byte{16, 32, 64, 128, 90, 210})
	if err := cs.readY4MFrames(context.Background(), &data); err != nil {
		t.Fatal(err)
	}
	frame := <-cs.videoFrames
	if frame.image.Width != 2 || frame.image.Height != 2 || frame.image.Format != ui.NV12 {
		t.Fatalf("frame = %#v", frame)
	}
	if len(frame.image.Planes[0]) != 4 || len(frame.image.Planes[1]) != 2 || len(frame.image.Planes[2]) != 0 {
		t.Fatalf("planes = %d/%d/%d", len(frame.image.Planes[0]), len(frame.image.Planes[1]), len(frame.image.Planes[2]))
	}
	if frame.image.Planes[1][0] != 90 || frame.image.Planes[1][1] != 210 {
		t.Fatalf("NV12 chroma = %v, want [90 210]", frame.image.Planes[1])
	}
	if frame.image.Strides != [3]int{2, 2, 0} {
		t.Fatalf("strides = %v, want [2 2 0]", frame.image.Strides)
	}
}

func TestReadY4MFramesAcceptsResolutionChanges(t *testing.T) {
	cs := &controllerSession{videoFrames: make(chan *decodedVideoFrame, 2), videoFree: make(chan []byte, 3)}
	var data bytes.Buffer
	data.WriteString("YUV4MPEG2 W2 H2 F30:1 Ip A1:1 C420mpeg2\nFRAME\n")
	data.Write([]byte{16, 32, 64, 128, 128, 128})
	data.WriteString("YUV4MPEG2 W4 H2 F30:1 Ip A1:1 C420mpeg2\nFRAME\n")
	data.Write(make([]byte, 4*2+2*(2*1)))
	if err := cs.readY4MFrames(context.Background(), &data); err != nil {
		t.Fatal(err)
	}
	first := <-cs.videoFrames
	second := <-cs.videoFrames
	if first.image.Width != 2 || first.image.Height != 2 {
		t.Fatalf("first frame = %dx%d", first.image.Width, first.image.Height)
	}
	if second.image.Width != 4 || second.image.Height != 2 {
		t.Fatalf("second frame = %dx%d", second.image.Width, second.image.Height)
	}
}

func TestParseY4MHeaderRejectsOversizedFrames(t *testing.T) {
	for _, header := range []string{
		"YUV4MPEG2 W8193 H1080 F60:1 C420mpeg2",
		"YUV4MPEG2 W8000 H6000 F30:1 C420mpeg2",
	} {
		if _, _, err := parseY4MHeader(header); err == nil {
			t.Fatalf("parseY4MHeader(%q) accepted an oversized frame", header)
		}
	}
}
