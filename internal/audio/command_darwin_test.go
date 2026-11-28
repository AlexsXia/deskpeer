package audio

import "testing"

func TestDarwinAudioCommandArgs(t *testing.T) {
	spec, err := darwinAudioInputSpec(SourceMicrophone)
	if err != nil {
		t.Fatal(err)
	}
	if spec != ":0" {
		t.Fatalf("default mic spec = %q", spec)
	}
	args := darwinFFmpegCaptureArgs(spec)
	if len(args) < 8 || args[len(args)-1] != "-" {
		t.Fatalf("capture args = %#v", args)
	}
	play := darwinFFplayArgs(48000, 2)
	if len(play) == 0 || play[len(play)-1] != "pipe:0" {
		t.Fatalf("play args = %#v", play)
	}
}
